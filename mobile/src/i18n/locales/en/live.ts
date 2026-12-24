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
};
