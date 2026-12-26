import { databaseService, type Provider } from './database-sqlite';
import { providerRegistry } from './plugins/providerRegistry';

const FALLBACK_TOOL_MODELS: Record<string, string[]> = {
    openai: ['gpt-6-luna'],
    anthropic: ['claude-haiku-5-5'],
    google: ['gemini-2.5-flash', 'gemini-2.0-flash', 'gemini-2.0-flash-exp', 'gemini-1.5-flash'],
};

const LUNA = /(?:^|\/)gpt-(\d{1,2})(?:[.-](\d{1,2}))?-luna(?:-latest|-\d{8}|-\d{4}-\d{2}-\d{2})?(?:\[1m\])?$/;
const HAIKU = /(?:^|\/)claude-haiku-(\d{1,2})(?:[.-](\d{1,2}))?(?:-latest|-\d{8}|-\d{4}-\d{2}-\d{2})?(?:\[1m\])?$/;

const SMALL_FAMILIES: Record<string, RegExp[]> = {
    openai: [LUNA, HAIKU],
    anthropic: [HAIKU, LUNA],
    openrouter: [LUNA, HAIKU],
    custom: [LUNA, HAIKU],
};

/**
 * The highest version a provider lists of the first of its SMALL_FAMILIES it
 * lists at all; the first listed wins a tie.
 */
function newestSmallModel(type: string, models: string[]): string | undefined {
    for (const family of SMALL_FAMILIES[type] ?? []) {
        let best: string | undefined;
        let bestVersion = -1;
        for (const id of models) {
            const match = family.exec(id);
            if (!match) continue;
            const version = Number(match[1]) * 100 + Number(match[2] ?? 0);
            if (version > bestVersion) {
                best = id;
                bestVersion = version;
            }
        }
        if (best) return best;
    }
    return undefined;
}

// Provider type priority order for auto-detection (plugin providers are included via their SDK type)
const PROVIDER_PRIORITY: Array<Provider['type'] | 'plugin'> = ['openai', 'anthropic', 'google', 'openrouter', 'custom', 'plugin'];

export interface ToolModelResult {
    model: string | null; // format: providerId:modelId
    isAutoDetected: boolean;
}

/**
 * Get the effective tool model - either user-configured or auto-detected
 */
export async function getEffectiveToolModel(): Promise<ToolModelResult> {
    // First check if user has manually configured a tool model
    const settings = databaseService.getSettings();
    if (settings) {
        try {
            const parsed = JSON.parse(settings.settingsData);
            if (parsed.toolModel?.model) {
                return {
                    model: parsed.toolModel.model,
                    isAutoDetected: false,
                };
            }
        } catch {
            // Ignore parse errors
        }
    }

    // Auto-detect based on enabled providers
    const autoDetected = await getAutoDetectedToolModel();
    return {
        model: autoDetected,
        isAutoDetected: true,
    };
}

const OFFICIAL_HOSTS = ['api.openai.com', 'api.anthropic.com', 'generativelanguage.googleapis.com'];

function isOfficialBaseURL(baseURL: string | null | undefined): boolean {
    if (!baseURL) return true;
    try {
        return OFFICIAL_HOSTS.includes(new URL(baseURL).hostname);
    } catch {
        // Unparseable base URL: treat as third-party so its model list decides.
        return false;
    }
}

// Extended provider info for unified handling of database and plugin providers
interface ExtendedProviderInfo {
    id: string;
    type: Provider['type'] | 'plugin';
    enabled: boolean;
    hasCredentials: boolean; // apiKey for DB providers, isAuthenticated for plugin providers
    officialBaseURL: boolean;
    knownModels: string[]; // enabled + listed model ids of a DB provider
    sdkType?: 'openai' | 'openai-compatible' | 'google' | 'anthropic'; // SDK type for plugin providers
}

/**
 * Auto-detect the best tool model based on enabled providers
 */
export async function getAutoDetectedToolModel(): Promise<string | null> {
    const dbProviders = databaseService.getAllProviders();

    // Convert database providers to extended format
    const extendedDbProviders: ExtendedProviderInfo[] = dbProviders.map((p: Provider) => ({
        id: p.id,
        type: p.type,
        enabled: p.enabled,
        hasCredentials: !!p.apiKey,
        officialBaseURL: isOfficialBaseURL(p.baseURL),
        knownModels: [...(Array.isArray(p.models) ? p.models : []), ...(Array.isArray(p.availableModels) ? p.availableModels.map(m => m?.id) : [])].filter(
            (id): id is string => typeof id === 'string'
        ),
    }));

    // Get plugin providers
    const pluginProvidersList = providerRegistry.list();
    const extendedPluginProviders: ExtendedProviderInfo[] = await Promise.all(
        pluginProvidersList.map(async registered => {
            const isAuth = await registered.definition.isAuthenticated();
            return {
                id: `plugin:${registered.pluginId}:${registered.definition.id}`,
                type: 'plugin' as const,
                enabled: true, // Plugin providers are always enabled when registered
                hasCredentials: isAuth,
                officialBaseURL: true,
                knownModels: [],
                sdkType: registered.definition.sdkType ?? 'openai',
            };
        })
    );

    // Combine all providers
    const allProviders = [...extendedDbProviders, ...extendedPluginProviders];

    // Get enabled providers sorted by priority
    // Filter out ACP providers as they manage their own tools and are not suitable as tool models
    const enabledProviders = allProviders
        .filter(p => p.enabled && p.hasCredentials && p.type !== 'acp')
        .sort((a, b) => {
            const aIndex = PROVIDER_PRIORITY.indexOf(a.type);
            const bIndex = PROVIDER_PRIORITY.indexOf(b.type);
            return aIndex - bIndex;
        });

    for (const provider of enabledProviders) {
        // For plugin providers, use their SDK type to find preferred models
        const providerTypeForModels = provider.type === 'plugin' ? provider.sdkType : provider.type;
        if (!providerTypeForModels) continue;
        const known = provider.knownModels;
        const newest = newestSmallModel(providerTypeForModels, known);
        const preferredModels = newest ? [newest] : (FALLBACK_TOOL_MODELS[providerTypeForModels] ?? []);

        // An OpenAI-type provider pointed at another vendor (GLM, a proxy…)
        // may not serve OpenAI's models: on a third-party base URL, only pick
        // a preferred model its model list actually has, else skip it.
        const toolModel = provider.officialBaseURL || known.length === 0 ? preferredModels[0] : preferredModels.find(m => known.includes(m));
        if (!toolModel) continue;
        return `${provider.id}:${toolModel}`;
    }

    return null;
}

/**
 * The model that picks a turn's skills: chat.skillModel, else the tool model.
 */
export async function getSkillToolModel(): Promise<ToolModelResult> {
    const settings = databaseService.getSettings();
    if (settings) {
        try {
            const model = JSON.parse(settings.settingsData)?.chat?.skillModel;
            if (typeof model === 'string' && model) return { model, isAutoDetected: false };
        } catch {
            // Ignore parse errors
        }
    }
    return getEffectiveToolModel();
}

/**
 * Get memory-specific tool model (falls back to general tool model)
 */
export async function getMemoryToolModel(): Promise<ToolModelResult> {
    // First check if user has configured a memory-specific tool model
    const settings = databaseService.getSettings();
    if (settings) {
        try {
            const parsed = JSON.parse(settings.settingsData);
            if (parsed.memory?.toolModel) {
                return {
                    model: parsed.memory.toolModel,
                    isAutoDetected: false,
                };
            }
        } catch {
            // Ignore parse errors
        }
    }

    // Fall back to general tool model
    return getEffectiveToolModel();
}
