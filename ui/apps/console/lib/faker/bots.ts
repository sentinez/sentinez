import { Bot } from '@sentinez/proto/sentinez/types/observe/v1/bot';

import { SampleStore } from '@/lib/faker/store';

// Made-up bots, their addresses those of the documentation ranges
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
