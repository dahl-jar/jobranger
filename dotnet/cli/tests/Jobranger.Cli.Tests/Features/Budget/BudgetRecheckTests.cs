using Jobranger.Cli.Features.Budget;
using static Jobranger.Cli.Tests.Mocks.BudgetGolden;
using BudgetEntry = Jobranger.Cli.Features.Budget.Budget;

namespace Jobranger.Cli.Tests.Features.Budget;

public sealed class BudgetRecheckTests {
    [Fact]
    public void ShouldEqualGolden_WhenEstimatingRecheck() {
        RecheckEstimate estimate = BudgetEntry.EstimateRecheck(RecheckAds, RecheckSystemChars, RecheckPrices);

        Assert.Equal(new RecheckEstimate(RecheckAds, RecheckUsd), estimate);
    }
}
