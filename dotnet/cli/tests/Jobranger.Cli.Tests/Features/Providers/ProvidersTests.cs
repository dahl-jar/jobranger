using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Providers;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Time.Testing;
using static Jobranger.Cli.Tests.Mocks.ProviderFixtures;
using ProviderClients = Jobranger.Cli.Features.Providers.Providers;

namespace Jobranger.Cli.Tests.Features.Providers;

public sealed class ProvidersTests {
    private const string routerKey = "sk-fake-router-key-0001";

    private static readonly Dictionary<string, string?> savedKeys = new() {
        ["anthropic_api_key"] = AnthropicKey,
        ["openai_api_key"] = OpenAIKey,
        ["openrouter_api_key"] = routerKey,
    };

    [Theory]
    [InlineData("Anthropic", Sonnet, "https://api.anthropic.com/v1/models/claude-sonnet-5-5", "x-api-key", AnthropicKey)]
    [InlineData("OpenAI", GptMini, "https://api.openai.com/v1/models/gpt-5-mini", "Authorization", "Bearer " + OpenAIKey)]
    [InlineData("OpenRouter", RouterModel, "https://openrouter.ai/api/v1/key", "Authorization", "Bearer " + routerKey)]
    public async Task ShouldUseOwnKeyAndOfficialUrl_WhenProviderIsBuilt(
        string providerName, string model, string url, string header, string value) {
        ProviderName provider = Enum.Parse<ProviderName>(providerName);
        using FakeApiHandler handler = FakeApiHandler.Json(401, ErrorBody);
        ModelConfig config = new() { Provider = provider, Model = model };
        using IModelClient client = await CreateAsync(handler, config, savedKeys);

        await client.CheckKeyAsync(TestContext.Current.CancellationToken);

        Assert.Equal((url, value), (handler.Last.Uri.ToString(), handler.Last.Header(header)));
    }

    private static Task<IModelClient> CreateAsync(
        FakeApiHandler handler, ModelConfig config, Dictionary<string, string?> keys) {
        ProviderClients providers = new(() => handler, ApiClock.Create());
        return providers.CreateAsync(config, Lookup(keys), supportsEffort: true, TestContext.Current.CancellationToken);
    }

    private static Func<string, CancellationToken, Task<string?>> Lookup(Dictionary<string, string?> keys) =>
        (name, cancellationToken) => Task.FromResult(keys.GetValueOrDefault(name));
}
