import type { game as idGame } from '../id/game';

export const game: Record<keyof typeof idGame, string> = {
  'game.title': 'Wuzz Grid',
  'game.start': 'Start',
  'game.playNow': 'Play Now',
  'game.streakDays': '{{count}}-day streak',
  'game.startStreak': 'Start your streak',
  'game.solvedSub': 'Solved in {{duration}} · {{streak}}',
  'game.todaySub': "Today's puzzle · {{size}}×{{size}} · {{streak}}",
  'game.ctaView': 'View',
  'game.ctaResume': 'Resume',
  'game.ctaPlay': 'Play',
};
