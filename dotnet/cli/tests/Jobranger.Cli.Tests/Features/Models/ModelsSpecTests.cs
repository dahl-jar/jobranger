using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Models;
using static Jobranger.Cli.Tests.Mocks.ProviderFixtures;
using ModelList = Jobranger.Cli.Features.Models.Models;

namespace Jobranger.Cli.Tests.Features.Models;

public sealed class ModelsSpecTests {
    private const string unknownModel = "vendor/unknown-model";

    [Fact]
    public void ShouldScaleCachePrices_WhenOverrideChangesListedModel() {
        ModelSpec? spec = ModelList.SpecFor(ProviderName.Anthropic, Sonnet, new PriceOverride(4m, 20m));

        Assert.Equal(new ModelSpec(4m, 20m, 0.2m, 5m, 8m, SupportsEffort: true), spec);
        Assert.Equal(
            new ModelSpec(2m, 8m, 0.2m, 2.5m, 4m, SupportsEffort: false),
            ModelList.SpecFor(ProviderName.OpenRouter, unknownModel, new PriceOverride(2m, 8m)));
    }
}
