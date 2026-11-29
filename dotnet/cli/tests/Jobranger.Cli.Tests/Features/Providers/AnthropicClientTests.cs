using System.Text.Json.Nodes;
using Jobranger.Cli.Features.Providers;
using Jobranger.Cli.Http;
using Jobranger.Cli.Tests.Mocks;
using static Jobranger.Cli.Tests.Mocks.ProviderFixtures;

namespace Jobranger.Cli.Tests.Features.Providers;

public sealed class AnthropicClientTests {
    [Fact]
    public async Task ShouldSendGoldenBody_WhenCallingAnthropic() {
        using FakeApiHandler handler = FakeApiHandler.Json(200, AnthropicMessage());

        await ClassifyAsync(handler);

        Assert.Equal(GoldenBody("anthropic"), handler.Last.Body);
    }

    [Fact]
    public async Task ShouldIgnoreEnv_WhenAnthropicBaseUrlIsSet() {
        using FakeApiHandler handler = FakeApiHandler.Json(200, AnthropicMessage());
        Environment.SetEnvironmentVariable("ANTHROPIC_BASE_URL", "http://elsewhere.example.test");
        try {
            await ClassifyAsync(handler);
        } finally {
            Environment.SetEnvironmentVariable("ANTHROPIC_BASE_URL", null);
        }

        Assert.Equal("https://api.anthropic.com/v1/messages", handler.Last.Uri.ToString());
    }

    [Fact]
    public async Task ShouldSplitCacheWrites_WhenReplyHasBreakdown() {
        string body = AnthropicMessage(reply => {
            reply["usage"]!["cache_creation_input_tokens"] = 300;
            reply["usage"]!["cache_creation"] = new JsonObject {
                ["ephemeral_5m_input_tokens"] = 200,
                ["ephemeral_1h_input_tokens"] = 100,
            };
        });
        using FakeApiHandler handler = FakeApiHandler.Json(200, body);

        ModelReply reply = await ClassifyAsync(handler);

        Assert.Equal(new TokenUsage(500, 200, 100, 2500, 400), reply.Usage);

        string unsplit = AnthropicMessage(unsplitReply => {
            unsplitReply["usage"]!["cache_creation_input_tokens"] = 300;
            unsplitReply["usage"]!["cache_creation"] = null;
        });
        using FakeApiHandler unsplitHandler = FakeApiHandler.Json(200, unsplit);

        ModelReply unsplitModelReply = await ClassifyAsync(unsplitHandler);

        Assert.Equal(new TokenUsage(500, 300, 0, 2500, 400), unsplitModelReply.Usage);
    }

    [Fact]
    public async Task ShouldLeaveKeyOutOfError_WhenDetailShowsKey() {
        using FakeApiHandler handler = FakeApiHandler.Json(400, "{\"error\":{\"message\":\"bad " + AnthropicKey + "\"}}");

        ApiException error = await Assert.ThrowsAsync<ApiException>(() => ClassifyAsync(handler));

        Assert.Equal("HTTP 400", error.Message);
    }

    private static async Task<ModelReply> ClassifyAsync(FakeApiHandler handler, bool supportsEffort = true) {
        using AnthropicClient client = new(AnthropicSender(handler), AnthropicKey, Sonnet, supportsEffort);
        return await client.ClassifyAsync(Prompt, AnthropicSchema, TestContext.Current.CancellationToken);
    }
}
