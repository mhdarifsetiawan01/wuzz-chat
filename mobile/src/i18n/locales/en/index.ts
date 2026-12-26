import { follows } from './follows';
import type { TranslationDict } from '../id';
import { common } from './common';
import { auth } from './auth';
import { chats } from './chats';
import { chat } from './chat';
import { groups } from './groups';
import { feed } from './feed';
import { settings } from './settings';
import { calls } from './calls';
import { stars } from './stars';
import { live } from './live';
import { game } from './game';
import { verification } from './verification';

export const enMessages: TranslationDict = {
  ...common,
  ...follows,
  ...auth,
  ...chats,
  ...chat,
  ...groups,
  ...feed,
  ...settings,
  ...calls,
  ...stars,
  ...live,
  ...game,
  ...verification,
};
