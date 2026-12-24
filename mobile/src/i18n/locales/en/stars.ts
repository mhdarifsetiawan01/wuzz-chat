import type { stars as idStars } from '../id/stars';

export const stars: Record<keyof typeof idStars, string> = {
  'stars.header.title': 'Star Balance',
  'stars.topUp.title': 'Add Stars',
  'stars.history.title': 'Star History',
  'stars.history.empty': 'No Star transactions yet.',
};
