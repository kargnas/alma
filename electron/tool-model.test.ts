import { describe, expect, it, vi } from 'vitest';

const { getAllProviders } = vi.hoisted(() => ({ getAllProviders: vi.fn() }));

vi.mock('./database-sqlite', () => ({ databaseService: { getAllProviders } }));
vi.mock('./plugins/providerRegistry', () => ({ providerRegistry: { list: () => [] } }));

import { getAutoDetectedToolModel } from './tool-model';

// The same cases as TestNewestSmallModel in server-go/internal/toolmodel.
describe('getAutoDetectedToolModel', () => {
    it.each([
        ['newest version wins', 'openai', '', ['gpt-5.6-luna', 'gpt-6-luna', 'gpt-6.1-luna', 'gpt-6.3-astra'], 'p:gpt-6.1-luna'],
        ['two-digit minor', 'openai', '', ['gpt-6.10-luna', 'gpt-6.9-luna'], 'p:gpt-6.10-luna'],
        ['a date is not a version', 'anthropic', '', ['claude-haiku-5-20270101', 'claude-haiku-5-5'], 'p:claude-haiku-5-5'],
        ['dotted and dated ids', 'anthropic', '', ['claude-haiku-4-5-20251001', 'claude-haiku-5.5'], 'p:claude-haiku-5.5'],
        ['proxy prefix and 1M suffix', 'anthropic', 'http://proxy:1/v1', ['claude-openai/gpt-6-luna[1m]', 'claude-haiku-5-5[1m]'], 'p:claude-haiku-5-5[1m]'],
        ['Luna before Haiku', 'custom', 'http://proxy:1/v1', ['auto/claude-haiku-5-5', 'zgap/openai/gpt-6-luna'], 'p:zgap/openai/gpt-6-luna'],
        [
            'Haiku without Luna',
            'openrouter',
            'https://openrouter.ai/api/v1',
            ['anthropic/claude-haiku-5.5', 'openai/gpt-6.2-sol'],
            'p:anthropic/claude-haiku-5.5',
        ],
        ['first listed wins a tie', 'custom', 'http://proxy:1/v1', ['auto/claude-haiku-5-5', 'claude/claude-haiku-5-5'], 'p:auto/claude-haiku-5-5'],
        ['other variants are not the model', 'custom', 'http://proxy:1/v1', ['x/gpt-6-luna-uncensored', 'my-gpt-6-luna'], null],
        ['custom provider without a list', 'custom', 'http://proxy:1/v1', [], null],
        ['official provider without a list', 'openai', '', [], 'p:gpt-6-luna'],
        ['Google keeps its list', 'google', 'http://proxy:1/v1', ['gemini-2.0-flash', 'gemini-2.5-flash'], 'p:gemini-2.5-flash'],
    ])('%s', async (_name, type, baseURL, models, want) => {
        getAllProviders.mockReturnValue([{ id: 'p', type, baseURL, models, availableModels: [], enabled: true, apiKey: 'k' }]);
        expect(await getAutoDetectedToolModel()).toBe(want);
    });
});
