import type {
  CreateBotRequest,
  UpdateBotRequest,
} from '@sentinez/proto/sentinez/apps/security/v1/security';
import { Bot } from '@sentinez/proto/sentinez/types/observe/v1/bot';

import { applyMask } from '@/lib/api/mask';
import { SampleStore } from '@/lib/faker/store';

// Made-up bots, kept by the server (./server.ts) until it restarts: their addresses those of the documentation ranges
const sampleBot = (bot: Partial<Bot>): Bot => Bot.fromPartial(bot);

export const botStore = new SampleStore<Bot>([
  sampleBot({
    id: 'bot_sample-search',
    name: 'SampleSearchBot',
    provider: 'Sample Search',
    description: 'Crawls the pages of the sample search engine',
    url: 'https://example.com/searchbot',
    tags: ['search', 'crawler'],
    userAgents: ['SampleSearchBot', 'SampleSearchBot-Image'],
    ips: ['192.0.2.0/25', '2001:db8:1::/48'],
  }),
  sampleBot({
    id: 'bot_sample-ai',
    name: 'SampleAIBot',
    provider: 'Sample AI',
    description: 'Fetches pages to train the sample language model',
    url: 'https://example.org/aibot',
    tags: ['ai'],
    userAgents: ['SampleAIBot'],
    ips: ['198.51.100.0/24'],
  }),
  sampleBot({
    id: 'bot_sample-uptime',
    name: 'SampleUptime',
    provider: 'Sample Monitoring',
    description: 'Checks that the sites of its customers answer',
    tags: ['monitoring'],
    userAgents: ['SampleUptime/1.0'],
  }),
]);

/** The bots whose name or provider contains query, as ListBots matches it */
export function filterBots(query = ''): Bot[] {
  const q = query.toLowerCase();
  return botStore
    .all()
    .filter((b) => b.name.toLowerCase().includes(q) || b.provider.toLowerCase().includes(q));
}

/** The bot of id, else the first one */
export const sampleBotOf = (id: string): Bot | undefined => botStore.find(id) ?? botStore.all()[0];

/** Adds the bot of req */
export function createSampleBot(req: CreateBotRequest): Bot {
  const bot = Bot.fromPartial({ ...req.bot, id: `bot_sample-${Date.now()}` });
  botStore.add(bot);
  return bot;
}

/** Updates the fields of a bot the mask of req names */
export function updateSampleBot({ id, bot: patch, updateMask }: UpdateBotRequest): Bot {
  const empty = Bot.fromPartial({});
  const stored = botStore.find(id) ?? empty;
  const bot = { ...applyMask(stored, patch, updateMask, empty), id };
  botStore.replace(id, bot);
  return bot;
}
