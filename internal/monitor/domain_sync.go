package monitor

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/likexian/whois"
	whoisparser "github.com/likexian/whois-parser"
	"github.com/openrdap/rdap"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/model"
	"github.com/renewa/renewa/internal/netguard"
	"github.com/uptrace/bun"
)

type DomainSyncService struct {
	db     *bun.DB
	guard  *netguard.Guard
	assets *ledger.AssetService
}

func NewDomainSyncService(bundb *bun.DB, guard *netguard.Guard, assets *ledger.AssetService) *DomainSyncService {
	return &DomainSyncService{db: bundb, guard: guard, assets: assets}
}

func (s *DomainSyncService) SyncAssetDomain(ctx context.Context, userID, assetID string) (model.AssetEnriched, error) {
	asset, err := s.assets.GetAsset(ctx, userID, assetID)
	if err != nil {
		return model.AssetEnriched{}, err
	}
	if asset.Kind != "domain" && asset.Kind != "ssl" {
		return model.AssetEnriched{}, ledger.NewError(http.StatusBadRequest, "NOT_DOMAIN_OR_SSL", "仅域名或 SSL 证书资产支持 RDAP/TLS 自动同步")
	}

	var dp model.AssetDomainProfileRow
	if err := s.db.NewSelect().Model(&dp).Where("asset_id = ? AND user_id = ?", assetID, userID).Scan(ctx); err != nil {
		return model.AssetEnriched{}, ledger.NewError(http.StatusBadRequest, "MISSING_DOMAIN_PROFILE", "缺少域名配置档案")
	}

	var expiryDate string
	var registrar string
	var nameservers []string
	var syncErr error

	if asset.Kind == "domain" && dp.AutoSyncRdap {
		if err := s.guard.ValidateTarget(ctx, dp.DomainName); err != nil {
			return model.AssetEnriched{}, ledger.NewError(http.StatusBadRequest, "SSRF_BLOCKED", err.Error())
		}
		expiryDate, registrar, nameservers, syncErr = s.lookupDomainExpiry(ctx, dp.DomainName)
	} else if dp.AutoSyncSSL {
		host := dp.DomainName
		if dp.SSLHost != nil && strings.TrimSpace(*dp.SSLHost) != "" {
			host = strings.TrimSpace(*dp.SSLHost)
		}
		port := dp.SSLPort
		if port <= 0 {
			port = 443
		}
		if err := s.guard.ValidateTarget(ctx, host); err != nil {
			return model.AssetEnriched{}, ledger.NewError(http.StatusBadRequest, "SSRF_BLOCKED", err.Error())
		}
		expiryDate, registrar, syncErr = s.lookupTLSCertExpiry(ctx, host, port)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	dp.LastSyncedAt = &now
	if syncErr != nil {
		errMsg := syncErr.Error()
		dp.LastSyncError = &errMsg
		dp.UpdatedAt = now
		_, _ = s.db.NewUpdate().Model(&dp).WherePK().Exec(ctx)
		return model.AssetEnriched{}, ledger.NewError(http.StatusBadGateway, "DOMAIN_SYNC_FAILED", errMsg)
	}

	dp.LastSyncError = nil
	if registrar != "" {
		dp.Registrar = &registrar
	}
	if len(nameservers) > 0 {
		b, _ := json.Marshal(nameservers)
		dp.NameserversJSON = string(b)
	}
	dp.UpdatedAt = now
	_, _ = s.db.NewUpdate().Model(&dp).WherePK().Exec(ctx)

	if expiryDate != "" {
		_, _ = s.assets.UpdateAsset(ctx, userID, assetID, map[string]any{
			"nextRenewalAt": expiryDate,
		})
	}
	return s.assets.GetAsset(ctx, userID, assetID)
}

func (s *DomainSyncService) SyncAllEnabled(ctx context.Context) (int, int) {
	var profiles []model.AssetDomainProfileRow
	if err := s.db.NewSelect().Model(&profiles).Where("auto_sync_rdap = 1 OR auto_sync_ssl = 1").Scan(ctx); err != nil {
		return 0, 0
	}
	okCnt, failCnt := 0, 0
	for _, p := range profiles {
		if _, err := s.SyncAssetDomain(ctx, p.UserID, p.AssetID); err != nil {
			failCnt++
		} else {
			okCnt++
		}
	}
	return okCnt, failCnt
}

func (s *DomainSyncService) lookupDomainExpiry(ctx context.Context, domain string) (string, string, []string, error) {
	// 1. Primary: RDAP via openrdap/rdap with SSRF-guarded HTTP client
	rdapClient := &rdap.Client{
		HTTP:      s.guard.HTTPClient(8 * time.Second),
		UserAgent: "Renewa-DomainSync/0.2",
	}
	req := (&rdap.Request{
		Type:    rdap.DomainRequest,
		Query:   domain,
		Timeout: 8 * time.Second,
	}).WithContext(ctx)

	if resp, err := rdapClient.Do(req); err == nil && resp != nil {
		if dom, ok := resp.Object.(*rdap.Domain); ok {
			var exp string
			for _, ev := range dom.Events {
				if strings.Contains(strings.ToLower(ev.Action), "expiration") {
					if t, pErr := time.Parse(time.RFC3339, ev.Date); pErr == nil {
						exp = t.UTC().Format("2006-01-02")
					} else if len(ev.Date) >= 10 {
						exp = ev.Date[:10]
					}
				}
			}
			var ns []string
			for _, n := range dom.Nameservers {
				if n.LDHName != "" {
					ns = append(ns, strings.ToLower(n.LDHName))
				}
			}
			if exp != "" {
				return exp, "", ns, nil
			}
		}
	}

	// 2. Fallback: WHOIS + likexian/whois-parser
	wClient := whois.NewClient()
	wClient.SetTimeout(8 * time.Second)
	raw, err := wClient.Whois(domain)
	if err != nil {
		return "", "", nil, fmt.Errorf("RDAP & WHOIS query failed for %s: %w", domain, err)
	}
	parsed, err := whoisparser.Parse(raw)
	if err != nil {
		return "", "", nil, fmt.Errorf("parse WHOIS for %s: %w", domain, err)
	}
	var exp string
	if parsed.Domain != nil {
		if parsed.Domain.ExpirationDateInTime != nil {
			exp = parsed.Domain.ExpirationDateInTime.UTC().Format("2006-01-02")
		} else if len(parsed.Domain.ExpirationDate) >= 10 {
			exp = parsed.Domain.ExpirationDate[:10]
		}
	}
	if exp == "" {
		return "", "", nil, fmt.Errorf("expiration date not found in RDAP/WHOIS response for %s", domain)
	}
	reg := ""
	if parsed.Registrar != nil {
		reg = strings.TrimSpace(parsed.Registrar.Name)
	}
	var ns []string
	if parsed.Domain != nil {
		ns = parsed.Domain.NameServers
	}
	return exp, reg, ns, nil
}

func (s *DomainSyncService) lookupTLSCertExpiry(ctx context.Context, host string, port int) (string, string, error) {
	dialer := s.guard.Dialer(8 * time.Second)
	rawConn, err := dialer.DialContext(ctx, "tcp", host+":"+strconv.Itoa(port))
	if err != nil {
		return "", "", fmt.Errorf("TLS connect %s:%d: %w", host, port, err)
	}
	defer rawConn.Close()

	_ = rawConn.SetDeadline(time.Now().Add(8 * time.Second))
	tlsConn := tls.Client(rawConn, &tls.Config{
		ServerName: host,
		MinVersion: tls.VersionTLS12,
	})
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		return "", "", fmt.Errorf("TLS handshake %s:%d: %w", host, port, err)
	}
	defer tlsConn.Close()

	certs := tlsConn.ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return "", "", fmt.Errorf("no peer certificates presented by %s:%d", host, port)
	}
	leaf := certs[0]
	issuer := leaf.Issuer.CommonName
	if issuer == "" && len(leaf.Issuer.Organization) > 0 {
		issuer = leaf.Issuer.Organization[0]
	}
	return leaf.NotAfter.UTC().Format("2006-01-02"), issuer, nil
}
