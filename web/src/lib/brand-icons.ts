import type { SimpleIcon } from "simple-icons";
import {
  si1password,
  siAkamai,
  siAlibabacloud,
  siAnthropic,
  siApple,
  siApplemusic,
  siAppletv,
  siBilibili,
  siBitwarden,
  siClaude,
  siCloudflare,
  siContabo,
  siCursor,
  siDeepseek,
  siDigitalocean,
  siDiscord,
  siDocker,
  siDropbox,
  siDuolingo,
  siExpressvpn,
  siFigma,
  siGithub,
  siGitlab,
  siGodaddy,
  siGoogle,
  siGooglecloud,
  siGoogledrive,
  siGooglegemini,
  siHbo,
  siHetzner,
  siIcloud,
  siJetbrains,
  siLetsencrypt,
  siLinear,
  siMedium,
  siMullvad,
  siNamecheap,
  siNetflix,
  siNetlify,
  siNordvpn,
  siNotion,
  siObsidian,
  siOvh,
  siPatreon,
  siPerplexity,
  siPlaystation,
  siPorkbun,
  siProton,
  siProtonmail,
  siProtonvpn,
  siRailway,
  siRaycast,
  siRender,
  siScaleway,
  siSetapp,
  siSpotify,
  siSteam,
  siSubstack,
  siSupabase,
  siTailscale,
  siTelegram,
  siTwitch,
  siVercel,
  siVultr,
  siX,
  siYoutube,
  siYoutubemusic,
} from "simple-icons";

export interface BrandIconMatch {
  id: string;
  label: string;
  path: string;
  hex: string;
  /** Whether the official brand mark is monochrome dark (adapts to dark/light foreground) */
  monochrome?: boolean;
}

interface BrandRule {
  keywords: readonly string[];
  icon: BrandIconMatch;
}

function fromSimpleIcon(icon: SimpleIcon, overrides?: Partial<BrandIconMatch>): BrandIconMatch {
  const hex = overrides?.hex ?? icon.hex;
  const monochrome =
    overrides?.monochrome ??
    ["000000", "181717", "111111", "0F0F0F", "222222"].includes(hex.toUpperCase());
  return {
    id: icon.slug,
    label: icon.title,
    path: icon.path,
    hex,
    monochrome,
    ...overrides,
  };
}

// High-frequency brands removed from recent simple-icons releases or niche VPS providers
const CUSTOM_BRAND_ICONS = {
  openai: {
    id: "openai",
    label: "OpenAI",
    hex: "10A37F",
    path: "M22.2819 9.8211a5.9847 5.9847 0 0 0-.5157-4.9108 6.0462 6.0462 0 0 0-6.5098-2.9A6.0651 6.0651 0 0 0 4.9807 4.1818a5.9847 5.9847 0 0 0-3.9977 2.9 6.0462 6.0462 0 0 0 .7427 7.0966 5.98 5.98 0 0 0 .511 4.9107 6.051 6.051 0 0 0 6.5146 2.9001A5.9847 5.9847 0 0 0 13.2599 24a6.0557 6.0557 0 0 0 5.7718-4.2058 5.9894 5.9894 0 0 0 3.9977-2.9001 6.0557 6.0557 0 0 0-.7475-7.0729zm-9.022 12.6081a4.4755 4.4755 0 0 1-2.8764-1.0408l.1419-.0804 4.7783-2.7582a.7948.7948 0 0 0 .3927-.6813v-6.7369l2.02 1.1686a.071.071 0 0 1 .038.052v5.5826a4.504 4.504 0 0 1-4.4945 4.4944zm-9.6607-4.1254a4.4708 4.4708 0 0 1-.5346-3.0137l.142.0852 4.783 2.7582a.7712.7712 0 0 0 .7806 0l5.8428-3.3685v2.3324a.0804.0804 0 0 1-.0332.0615L9.74 19.9502a4.4992 4.4992 0 0 1-6.1408-1.6464zM2.3408 7.8956a4.485 4.485 0 0 1 2.3655-1.9728V11.6a.7664.7664 0 0 0 .3879.6765l5.8144 3.3543-2.0201 1.1685a.0757.0757 0 0 1-.071 0l-4.8303-2.7865A4.504 4.504 0 0 1 2.3408 7.872zm16.5963 3.8558L13.1038 8.364 15.1192 7.2a.0757.0757 0 0 1 .071 0l4.8303 2.7913a4.4944 4.4944 0 0 1-.6765 8.1042v-5.6772a.79.79 0 0 0-.407-.667zm2.0107-3.0231l-.142-.0852-4.7735-2.7818a.7759.7759 0 0 0-.7854 0L9.409 9.2297V6.8974a.0662.0662 0 0 1 .0284-.0615l4.8303-2.7866a4.4992 4.4992 0 0 1 6.6802 4.66zM8.3065 12.863l-2.02-1.1638a.0804.0804 0 0 1-.038-.0567V6.0742a4.4992 4.4992 0 0 1 7.3757-3.4537l-.142.0805L8.704 5.459a.7948.7948 0 0 0-.3927.6813zm1.0976-2.3654l2.602-1.4998 2.6069 1.4998v2.9994l-2.5974 1.4997-2.6067-1.4997Z",
  } satisfies BrandIconMatch,
  microsoft: {
    id: "microsoft",
    label: "Microsoft",
    hex: "00A4EF",
    path: "M1 1h10.4v10.4H1V1zm11.6 0H23v10.4H12.6V1zM1 12.6h10.4V23H1V12.6zm11.6 0H23V23H12.6V12.6z",
  } satisfies BrandIconMatch,
  adobe: {
    id: "adobe",
    label: "Adobe",
    hex: "FF0000",
    path: "M14.86 3H23v19zM9.14 3H1v19zM12 10l5.18 12h-3.44l-1.56-3.82H8.46z",
  } satisfies BrandIconMatch,
  aws: {
    id: "aws",
    label: "AWS",
    hex: "FF9900",
    path: "M18.75 11.35a4.32 4.32 0 0 1-.79-.08 3.9 3.9 0 0 1-.73-.23l-.17-.08a.35.35 0 0 1-.16-.31v-.88a.29.29 0 0 1 .3-.29c.07 0 .14.02.21.06a3.5 3.5 0 0 0 1.25.25c.66 0 1.07-.26 1.07-.75 0-.34-.2-.57-.83-.77l-.7-.22c-1.02-.32-1.51-.95-1.51-1.85 0-1.18.92-1.97 2.27-1.97.45 0 .92.08 1.28.22.17.07.25.18.25.35v.82a.28.28 0 0 1-.29.29c-.07 0-.15-.03-.24-.07a2.84 2.84 0 0 0-1.01-.19c-.6 0-.96.24-.96.69 0 .35.22.56.9.77l.68.21c1 .32 1.48.92 1.48 1.83 0 1.25-.94 2.04-2.3 2.04zm-8.44-.11-.98-3.9-.98 3.9a.34.34 0 0 1-.34.27h-1.08a.32.32 0 0 1-.32-.25L4.82 4.7a.36.36 0 0 1-.02-.12.24.24 0 0 1 .26-.24h1.16a.33.33 0 0 1 .34.27l1.02 4.44 1.07-4.44a.34.34 0 0 1 .34-.27h.93a.34.34 0 0 1 .34.27l1.06 4.44 1.02-4.44a.33.33 0 0 1 .34-.27h1.11a.24.24 0 0 1 .26.24c0 .04 0 .08-.02.12l-1.78 6.56a.32.32 0 0 1-.32.25h-1.08a.34.34 0 0 1-.34-.27zM20.62 17.24c-2.55 1.88-6.25 2.88-9.43 2.88-4.47 0-8.49-1.65-11.53-4.4-.24-.22-.03-.52.26-.35 3.28 1.91 7.34 3.06 11.53 3.06 2.83 0 5.94-.59 8.8-1.8.43-.19.79.28.37.61zm1.07-1.22c-.33-.42-2.16-.2-2.99-.1-.25.03-.29-.19-.06-.35 1.46-1.03 3.86-.73 4.14-.39.28.35-.07 2.75-1.45 3.9-.21.18-.41.08-.32-.15.31-.78 1.01-2.49.68-2.91z",
  } satisfies BrandIconMatch,
  bandwagon: {
    id: "bandwagonhost",
    label: "BandwagonHOST",
    hex: "4F46E5",
    // Sleek layered server/route emblem
    path: "M3 5.5A2.5 2.5 0 0 1 5.5 3h13A2.5 2.5 0 0 1 21 5.5v3A2.5 2.5 0 0 1 18.5 11h-13A2.5 2.5 0 0 1 3 8.5v-3Zm3.5 1a1 1 0 1 0 0 2 1 1 0 0 0 0-2ZM10 7a.75.75 0 0 0 0 1.5h7.5a.75.75 0 0 0 0-1.5H10ZM3 15.5A2.5 2.5 0 0 1 5.5 13h13a2.5 2.5 0 0 1 2.5 2.5v3a2.5 2.5 0 0 1-2.5 2.5h-13A2.5 2.5 0 0 1 3 18.5v-3Zm3.5 1a1 1 0 1 0 0 2 1 1 0 0 0 0-2ZM10 17a.75.75 0 0 0 0 1.5h4.5a.75.75 0 0 0 0-1.5H10Zm7.5-.25-1.75 2.25h1.5L16.5 21l2.75-2.5h-1.5l.75-1.75Z",
  } satisfies BrandIconMatch,
  dmit: {
    id: "dmit",
    label: "DMIT",
    hex: "0284C7",
    // Geometric diamond network emblem
    path: "M12 2 22 12 12 22 2 12 12 2Zm0 4.24L6.24 12 12 17.76 17.76 12 12 6.24Zm0 2.76 3 3-3 3-3-3 3-3Z",
  } satisfies BrandIconMatch,
  cloudcone: {
    id: "cloudcone",
    label: "CloudCone",
    hex: "F59E0B",
    // Cloud + cone geometric silhouette
    path: "M7.5 17.5h9.25a4.25 4.25 0 0 0 .82-8.42A5.75 5.75 0 0 0 6.4 7.75 4.5 4.5 0 0 0 7.5 17.5Zm4.5 4.25-3.25-3.25h6.5L12 21.75Z",
  } satisfies BrandIconMatch,
  racknerd: {
    id: "racknerd",
    label: "RackNerd",
    hex: "2563EB",
    // Stacked rack unit bars
    path: "M4 4.5A1.5 1.5 0 0 1 5.5 3h13A1.5 1.5 0 0 1 20 4.5v3A1.5 1.5 0 0 1 18.5 9h-13A1.5 1.5 0 0 1 4 7.5v-3ZM4 10.5A1.5 1.5 0 0 1 5.5 9h13a1.5 1.5 0 0 1 1.5 1.5v3a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 13.5v-3ZM4 16.5A1.5 1.5 0 0 1 5.5 15h13a1.5 1.5 0 0 1 1.5 1.5v3a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 19.5v-3ZM7 5.25a.75.75 0 1 0 0 1.5.75.75 0 0 0 0-1.5Zm0 6a.75.75 0 1 0 0 1.5.75.75 0 0 0 0-1.5Zm0 6a.75.75 0 1 0 0 1.5.75.75 0 0 0 0-1.5Z",
  } satisfies BrandIconMatch,
};

// Ordered from most specific to broader fallback keywords
const BRAND_RULES: readonly BrandRule[] = [
  // AI & Assistants
  { keywords: ["chatgpt", "openai", "gpt-4", "gpt plus"], icon: CUSTOM_BRAND_ICONS.openai },
  { keywords: ["claude"], icon: fromSimpleIcon(siClaude) },
  { keywords: ["anthropic"], icon: fromSimpleIcon(siAnthropic) },
  { keywords: ["gemini"], icon: fromSimpleIcon(siGooglegemini) },
  { keywords: ["deepseek"], icon: fromSimpleIcon(siDeepseek) },
  { keywords: ["perplexity"], icon: fromSimpleIcon(siPerplexity) },
  { keywords: ["cursor"], icon: fromSimpleIcon(siCursor) },

  // Apple ecosystem (specific before generic apple)
  { keywords: ["icloud"], icon: fromSimpleIcon(siIcloud) },
  { keywords: ["apple music"], icon: fromSimpleIcon(siApplemusic) },
  { keywords: ["apple tv"], icon: fromSimpleIcon(siAppletv) },
  { keywords: ["apple one", "apple"], icon: fromSimpleIcon(siApple) },

  // Streaming, Media & Gaming
  { keywords: ["netflix"], icon: fromSimpleIcon(siNetflix) },
  { keywords: ["spotify"], icon: fromSimpleIcon(siSpotify) },
  { keywords: ["youtube music"], icon: fromSimpleIcon(siYoutubemusic) },
  { keywords: ["youtube"], icon: fromSimpleIcon(siYoutube) },
  { keywords: ["bilibili", "b站", "大会员"], icon: fromSimpleIcon(siBilibili) },
  { keywords: ["hbo", "max.com"], icon: fromSimpleIcon(siHbo) },
  { keywords: ["twitch"], icon: fromSimpleIcon(siTwitch) },
  { keywords: ["steam"], icon: fromSimpleIcon(siSteam) },
  { keywords: ["playstation", "ps plus", "psn"], icon: fromSimpleIcon(siPlaystation) },
  { keywords: ["patreon"], icon: fromSimpleIcon(siPatreon) },
  { keywords: ["substack"], icon: fromSimpleIcon(siSubstack) },
  { keywords: ["medium"], icon: fromSimpleIcon(siMedium) },
  { keywords: ["duolingo", "多邻国"], icon: fromSimpleIcon(siDuolingo) },

  // Dev, Design & Productivity
  { keywords: ["jetbrains", "intellij", "webstorm", "pycharm"], icon: fromSimpleIcon(siJetbrains, { hex: "FE315D", monochrome: false }) },
  { keywords: ["github", "copilot"], icon: fromSimpleIcon(siGithub) },
  { keywords: ["gitlab"], icon: fromSimpleIcon(siGitlab) },
  { keywords: ["vercel"], icon: fromSimpleIcon(siVercel) },
  { keywords: ["netlify"], icon: fromSimpleIcon(siNetlify) },
  { keywords: ["supabase"], icon: fromSimpleIcon(siSupabase) },
  { keywords: ["railway"], icon: fromSimpleIcon(siRailway) },
  { keywords: ["render"], icon: fromSimpleIcon(siRender) },
  { keywords: ["docker"], icon: fromSimpleIcon(siDocker) },
  { keywords: ["figma"], icon: fromSimpleIcon(siFigma) },
  { keywords: ["notion"], icon: fromSimpleIcon(siNotion) },
  { keywords: ["linear"], icon: fromSimpleIcon(siLinear) },
  { keywords: ["raycast"], icon: fromSimpleIcon(siRaycast) },
  { keywords: ["obsidian"], icon: fromSimpleIcon(siObsidian) },
  { keywords: ["setapp"], icon: fromSimpleIcon(siSetapp) },
  { keywords: ["microsoft", "office 365", "microsoft 365", "xbox", "azure", "onedrive"], icon: CUSTOM_BRAND_ICONS.microsoft },
  { keywords: ["adobe", "photoshop", "creative cloud"], icon: CUSTOM_BRAND_ICONS.adobe },
  { keywords: ["dropbox"], icon: fromSimpleIcon(siDropbox) },
  { keywords: ["google drive"], icon: fromSimpleIcon(siGoogledrive) },
  { keywords: ["google cloud", "gcp"], icon: fromSimpleIcon(siGooglecloud) },
  { keywords: ["google one", "google workspace", "google"], icon: fromSimpleIcon(siGoogle) },

  // Security, VPN & Messaging
  { keywords: ["1password"], icon: fromSimpleIcon(si1password) },
  { keywords: ["bitwarden"], icon: fromSimpleIcon(siBitwarden) },
  { keywords: ["proton vpn", "protonvpn"], icon: fromSimpleIcon(siProtonvpn) },
  { keywords: ["proton mail", "protonmail"], icon: fromSimpleIcon(siProtonmail) },
  { keywords: ["proton"], icon: fromSimpleIcon(siProton) },
  { keywords: ["tailscale"], icon: fromSimpleIcon(siTailscale) },
  { keywords: ["mullvad"], icon: fromSimpleIcon(siMullvad) },
  { keywords: ["nordvpn"], icon: fromSimpleIcon(siNordvpn) },
  { keywords: ["expressvpn"], icon: fromSimpleIcon(siExpressvpn) },
  { keywords: ["telegram"], icon: fromSimpleIcon(siTelegram) },
  { keywords: ["discord", "nitro"], icon: fromSimpleIcon(siDiscord) },
  { keywords: ["twitter", "x premium"], icon: fromSimpleIcon(siX) },

  // Domains, SSL & Cloud/VPS Providers
  { keywords: ["let's encrypt", "letsencrypt"], icon: fromSimpleIcon(siLetsencrypt) },
  { keywords: ["cloudflare"], icon: fromSimpleIcon(siCloudflare) },
  { keywords: ["porkbun"], icon: fromSimpleIcon(siPorkbun) },
  { keywords: ["namecheap"], icon: fromSimpleIcon(siNamecheap) },
  { keywords: ["godaddy"], icon: fromSimpleIcon(siGodaddy) },
  { keywords: ["bandwagon", "bwh", "搬瓦工"], icon: CUSTOM_BRAND_ICONS.bandwagon },
  { keywords: ["dmit"], icon: CUSTOM_BRAND_ICONS.dmit },
  { keywords: ["cloudcone"], icon: CUSTOM_BRAND_ICONS.cloudcone },
  { keywords: ["racknerd"], icon: CUSTOM_BRAND_ICONS.racknerd },
  { keywords: ["digitalocean"], icon: fromSimpleIcon(siDigitalocean) },
  { keywords: ["hetzner"], icon: fromSimpleIcon(siHetzner) },
  { keywords: ["vultr"], icon: fromSimpleIcon(siVultr) },
  { keywords: ["linode", "akamai"], icon: fromSimpleIcon(siAkamai) },
  { keywords: ["ovh"], icon: fromSimpleIcon(siOvh) },
  { keywords: ["scaleway"], icon: fromSimpleIcon(siScaleway) },
  { keywords: ["contabo"], icon: fromSimpleIcon(siContabo) },
  { keywords: ["alibaba", "aliyun", "阿里云"], icon: fromSimpleIcon(siAlibabacloud) },
  { keywords: ["aws", "amazon", "lightsail", "ec2"], icon: CUSTOM_BRAND_ICONS.aws },
];

export function resolveBrandIcon(input: {
  name?: string | null;
  providerName?: string | null;
  renewalUrl?: string | null;
}): BrandIconMatch | null {
  const haystack = [input.providerName, input.name, input.renewalUrl]
    .filter(Boolean)
    .join(" ")
    .toLowerCase();

  if (!haystack) return null;

  for (const rule of BRAND_RULES) {
    if (rule.keywords.some((kw) => haystack.includes(kw))) {
      return rule.icon;
    }
  }

  return null;
}
