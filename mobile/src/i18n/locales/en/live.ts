import type { live as idLive } from '../id/live';

export const live: Record<keyof typeof idLive, string> = {
  'live.banner.live': 'LIVE',
  'live.banner.paused': 'PAUSED',
  'live.banner.join': 'Join',
  'live.banner.resume': 'Resume',
  'live.banner.pausedSub': 'Live paused · 0% media usage · viewer tickets remain valid',
  'live.banner.resumeA11y': 'Resume Live stream',
  'live.banner.joinA11y': 'Join Live stream {{title}}',
  'live.banner.viewers': '{{count}} viewers',
  'live.banner.ticket': 'Ticket',
  'live.permission.title': 'Live broadcast permissions',
  'live.permission.both': 'Allow camera and microphone access to start broadcasting.',
  'live.permission.camera': 'Allow camera access to start broadcasting.',
  'live.permission.microphone': 'Allow microphone access to start broadcasting.',
  'live.permission.settings': 'Open Settings',
  'live.permission.cancel': 'Cancel',
  'live.permission.unavailable': 'Camera or microphone permissions could not be checked. Try again.',
  'live.broadcast.unavailable': 'The camera and microphone could not be enabled.',
  'live.broadcast.retry': 'Try enabling broadcast',
};
