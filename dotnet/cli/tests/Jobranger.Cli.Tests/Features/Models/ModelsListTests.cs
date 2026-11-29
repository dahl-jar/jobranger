using System.Text.Json.Nodes;
using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Models;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Time.Testing;
using static Jobranger.Cli.Tests.Mocks.ProviderFixtures;
using ModelList = Jobranger.Cli.Features.Models.Models;

namespace Jobranger.Cli.Tests.Features.Models;

public sealed class ModelsListTests {
    private const string routerName = "Vendor: Model One";
    private readonly FakeTimeProvider time = ApiClock.Create();

    [Fact]
    public async Task ShouldConvertPerTokenPrices_WhenListingOpenRouter() {
        IReadOnlyList<ModelInfo> models = await ListRouterAsync(Entry());

        Assert.Equal([new ModelInfo(RouterModel, routerName, 0.5m, 1.5m, Batch: false)], models);
    }

    private static JsonObject Entry(string id = RouterModel, JsonObject? pricing = null) => new() {
        ["id"] = id,
        ["name"] = routerName,
        ["pricing"] = pricing ?? Pricing("0.0000005", "0.0000015"),
    };

    private static JsonObject Pricing(string prompt, string completion) => new() {
        ["prompt"] = prompt,
        ["completion"] = completion,
    };

    private static string Listing(params JsonNode[] entries) =>
        new JsonObject { ["data"] = new JsonArray([.. entries.Select(entry => entry.DeepClone())]) }.ToJsonString();

    private async Task<IReadOnlyList<ModelInfo>> ListRouterAsync(params JsonNode[] entries) {
        using FakeApiHandler handler = FakeApiHandler.Json(200, Listing(entries));
        return await ListAsync(handler, ProviderName.OpenRouter, null);
    }

    private Task<IReadOnlyList<ModelInfo>> ListAsync(
        FakeApiHandler handler, ProviderName provider, string? key, string url = OllamaRoot) {
        ModelList models = new(() => handler, time);
        return ApiClock.RunAsync(time, models.ListAsync(provider, key, url, TestContext.Current.CancellationToken));
    }
}
