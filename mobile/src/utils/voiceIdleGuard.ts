export const VOICE_AUDIO_PUBLISH_OPTIONS = {
  audioBitrate: 36000,
  dtx: false,
  red: true,
} as const;

export const VOICE_ACTIVITY_THROTTLE_MS = 30000;
export const VOICE_IDLE_WARNING_DEFAULT_SECONDS = 60;

export interface VoiceActivityThrottle {
  canReport: (nowMs?: number) => boolean;
  markReported: (nowMs?: number) => void;
  reset: () => void;
}

export function createVoiceActivityThrottle(minIntervalMs: number = VOICE_ACTIVITY_THROTTLE_MS): VoiceActivityThrottle {
  let lastReportedAt = 0;
  return {
    canReport(nowMs: number = Date.now()): boolean {
      if (lastReportedAt === 0) return true;
      return nowMs - lastReportedAt >= minIntervalMs;
    },
    markReported(nowMs: number = Date.now()): void {
      lastReportedAt = nowMs;
    },
    reset(): void {
      lastReportedAt = 0;
    },
  };
}

export function nextIdleCountdownSecond(secondsLeft: number | null): {
  nextSeconds: number | null;
  shouldAutoLeave: boolean;
} {
  if (secondsLeft === null) {
    return { nextSeconds: null, shouldAutoLeave: false };
  }
  if (secondsLeft <= 1) {
    return { nextSeconds: 0, shouldAutoLeave: true };
  }
  return { nextSeconds: secondsLeft - 1, shouldAutoLeave: false };
}
