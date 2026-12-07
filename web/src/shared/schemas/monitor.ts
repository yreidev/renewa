import { z } from "zod";
import {
  HeartbeatStatusSchema,
  IdSchema,
  IsoDatetimeSchema,
  MonitorStateSchema,
  MonitorTypeSchema,
} from "./common.js";

export const MonitorSchema = z.object({
  id: IdSchema,
  userId: IdSchema,
  assetId: IdSchema.nullable().default(null),
  name: z.string().trim().min(1).max(120),
  type: MonitorTypeSchema,
  target: z.string().trim().min(1).max(512),
  intervalSeconds: z.number().int().min(30).max(86400).default(300),
  timeoutMs: z.number().int().min(500).max(60000).default(5000),
  expectedStatus: z.number().int().min(100).max(599).nullable().default(200),
  enabled: z.boolean().default(true),
  currentState: MonitorStateSchema.default("unknown"),
  consecutiveFailures: z.number().int().min(0).default(0),
  lastCheckedAt: IsoDatetimeSchema.nullable().default(null),
  lastStateChangedAt: IsoDatetimeSchema.nullable().default(null),
  createdAt: IsoDatetimeSchema,
  updatedAt: IsoDatetimeSchema,
});
export type Monitor = z.infer<typeof MonitorSchema>;

const CreateMonitorBaseSchema = z.object({
  assetId: IdSchema.nullable().optional(),
  name: z.string().trim().min(1).max(120),
  type: MonitorTypeSchema,
  target: z.string().trim().min(1).max(512),
  intervalSeconds: z.number().int().min(30).max(86400).default(300),
  timeoutMs: z.number().int().min(500).max(60000).default(5000),
  expectedStatus: z.number().int().min(100).max(599).nullable().optional(),
  enabled: z.boolean().default(true),
});

export const CreateMonitorInputSchema = CreateMonitorBaseSchema.superRefine((data, ctx) => {
  if (data.type === "http") {
    if (!data.target.startsWith("http://") && !data.target.startsWith("https://")) {
      ctx.addIssue({
        code: "custom",
        path: ["target"],
        message: "HTTP monitor target must start with http:// or https://",
      });
    }
  } else if (data.type === "tcp") {
    // Supports host:port or [ipv6]:port
    const tcpPattern = /^(?:\[[^\]]+\]|[^:\s]+):(\d{1,5})$/;
    const match = tcpPattern.exec(data.target);
    const port = match ? Number.parseInt(match[1]!, 10) : 0;
    if (!match || port < 1 || port > 65535) {
      ctx.addIssue({
        code: "custom",
        path: ["target"],
        message: "TCP monitor target must use host:port or [ipv6]:port with port 1-65535",
      });
    }
  }
});
export type CreateMonitorInput = z.infer<typeof CreateMonitorInputSchema>;

export const UpdateMonitorInputSchema = CreateMonitorBaseSchema.partial();
export type UpdateMonitorInput = z.infer<typeof UpdateMonitorInputSchema>;

export const MonitorHeartbeatSchema = z.object({
  id: IdSchema,
  userId: IdSchema,
  monitorId: IdSchema,
  status: HeartbeatStatusSchema,
  latencyMs: z.number().int().min(0).nullable().default(null),
  errorMessage: z.string().max(1000).nullable().default(null),
  checkedAt: IsoDatetimeSchema,
});
export type MonitorHeartbeat = z.infer<typeof MonitorHeartbeatSchema>;

export const MonitorUptimeSummarySchema = z.object({
  uptime24hPercent: z.number().min(0).max(100).nullable(),
  uptime7dPercent: z.number().min(0).max(100).nullable(),
  uptime30dPercent: z.number().min(0).max(100).nullable(),
  avgLatencyMs: z.number().min(0).nullable(),
  recentHeartbeats: z.array(MonitorHeartbeatSchema),
});
export type MonitorUptimeSummary = z.infer<typeof MonitorUptimeSummarySchema>;

export const MonitorWithHeartbeatsSchema = MonitorSchema.extend({
  summary: MonitorUptimeSummarySchema,
});
export type MonitorWithHeartbeats = z.infer<typeof MonitorWithHeartbeatsSchema>;
