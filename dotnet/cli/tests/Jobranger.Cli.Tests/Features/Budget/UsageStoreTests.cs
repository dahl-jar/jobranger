using System.Runtime.Versioning;
using Jobranger.Cli.Features.Budget;
using Jobranger.Cli.Tests.Mocks;
using BudgetEntry = Jobranger.Cli.Features.Budget.Budget;

namespace Jobranger.Cli.Tests.Features.Budget;

[UnsupportedOSPlatform("windows")]
public sealed class UsageStoreTests : IDisposable {
    private static readonly DateOnly octoberFirst = new(2026, 10, 1);
    private static readonly DateOnly day = new(2026, 10, 9);

    private readonly TestDatabase db = new();
    private readonly UsageStore usage;
    private readonly BudgetEntry budget;

    public UsageStoreTests() {
        usage = new(db.Connection);
        budget = new(db.Connection);
    }

    public void Dispose() => db.Dispose();

    [Fact]
    public void ShouldAddUp_WhenUsageIsAddedTwiceOnSameDay() {
        UsageCounts call = new(Calls: 1, InputTokens: 10, OutputTokens: 5, CostUsd: 0.5, AdsChecked: 1);

        usage.Add(day, call);
        usage.Add(day, call with { AdsRead = 7 });

        budget.Record(new SpendRecord(new DateOnly(2026, 10, 15), new TokenCounts(100, 10, 20, 30, 40), 0.25m));

        Assert.Equal(
            [new UsageDay("2026-10-09", 2, 20, 10, 1.0, 7, 2), new UsageDay("2026-10-15", 1, 160, 40, 0.25, 0, 1)],
            usage.Days(octoberFirst));
    }

    [Theory]
    [InlineData(double.PositiveInfinity)]
    [InlineData(double.NaN)]
    [InlineData(-0.01)]
    public void ShouldRejectCost_WhenNotFiniteOrNegative(double cost) {
        ArgumentOutOfRangeException refused =
            Assert.Throws<ArgumentOutOfRangeException>(() => usage.Add(day, new UsageCounts(Calls: 1, CostUsd: cost)));

        Assert.Contains("cost_usd", refused.Message, StringComparison.Ordinal);
    }
}
