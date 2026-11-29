using System.Text.Json.Nodes;
using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Providers;
using Jobranger.Cli.Tests.Mocks;
using static Jobranger.Cli.Tests.Mocks.ProviderFixtures;

namespace Jobranger.Cli.Tests.Features.Providers;

public sealed class OpenAICompatClientTests {
    private const string openAIReply = "openai_completion.json";
    private const string routerReply = "openrouter_completion.json";
    private const string ollamaReply = "ollama_completion.json";
    [Theory]
    [InlineData("OpenAI", GptMini, openAIReply)]
    [InlineData("OpenRouter", RouterModel, routerReply)]
    [InlineData("Ollama", OllamaModel, ollamaReply)]
    public async Task ShouldSendGoldenBody_WhenCallingOpenAICompatible(string providerName, string model, string fixture) {
        ProviderName provider = Enum.Parse<ProviderName>(providerName);
        using FakeApiHandler handler = FakeApiHandler.Json(200, Completion(fixture));

        await ClassifyAsync(handler, provider, model, supportsEffort: provider == ProviderName.OpenAI);

        Assert.Equal(GoldenBody(provider.ToString().ToLowerInvariant()), handler.Last.Body);
    }

    [Fact]
    public async Task ShouldSubtractCachedTokens_WhenReplyCountsCache() {
        using FakeApiHandler handler = FakeApiHandler.Json(200, Completion(openAIReply));

        ModelReply reply = await ClassifyAsync(handler, ProviderName.OpenAI, GptMini, supportsEffort: true);

        Assert.Equal(new TokenUsage(500, 0, 0, 2500, 400), reply.Usage);

        string uncached = Completion(openAIReply, uncachedReply => uncachedReply["usage"]!["prompt_tokens_details"]!["cached_tokens"] = null);
        using FakeApiHandler uncachedHandler = FakeApiHandler.Json(200, uncached);

        ModelReply uncachedModelReply = await ClassifyAsync(uncachedHandler, ProviderName.OpenAI, GptMini, supportsEffort: true);

        Assert.Equal(new TokenUsage(3000, 0, 0, 0, 400), uncachedModelReply.Usage);
    }

    [Fact]
    public async Task ShouldReturnNoUsage_WhenReplyHasNone() {
        string body = Completion(openAIReply, reply => reply.Remove("usage"));
        using FakeApiHandler handler = FakeApiHandler.Json(200, body);

        ModelReply reply = await ClassifyAsync(handler, ProviderName.OpenAI, GptMini, supportsEffort: true);

        Assert.Null(reply.Usage);
    }

    [Fact]
    public async Task ShouldUseReportedCost_WhenProviderIsOpenRouter() {
        using FakeApiHandler handler = FakeApiHandler.Json(200, Completion(routerReply));

        ModelReply reply = await ClassifyAsync(handler, ProviderName.OpenRouter, RouterModel, supportsEffort: false);

        Assert.Equal(0.0042m, reply.ReportedCostUsd);

        using FakeApiHandler otherHandler = FakeApiHandler.Json(200, Completion(routerReply));

        ModelReply otherReply = await ClassifyAsync(otherHandler, ProviderName.OpenAI, GptMini, supportsEffort: false);

        Assert.Null(otherReply.ReportedCostUsd);
    }

    private static OpenAICompatClient Client(
        FakeApiHandler handler, ProviderName provider, string model, bool supportsEffort) =>
        new(OpenAISender(handler), provider, OpenAIKey, model, OllamaRoot, supportsEffort);

    private static async Task<ModelReply> ClassifyAsync(
        FakeApiHandler handler, ProviderName provider, string model, bool supportsEffort) {
        using OpenAICompatClient client = Client(handler, provider, model, supportsEffort);
        return await client.ClassifyAsync(Prompt, OpenAISchema, TestContext.Current.CancellationToken);
    }
}
