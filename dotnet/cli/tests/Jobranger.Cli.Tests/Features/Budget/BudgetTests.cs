using System.Runtime.Versioning;
using Jobranger.Cli.Config;
using Jobranger.Cli.Features.Budget;
using Jobranger.Cli.Tests.Mocks;
using static Jobranger.Cli.Tests.Mocks.BudgetGolden;
using BudgetEntry = Jobranger.Cli.Features.Budget.Budget;

namespace Jobranger.Cli.Tests.Features.Budget;

[UnsupportedOSPlatform("windows")]
public sealed class BudgetTests : IDisposable {
    private const decimal inFlightUsd = 0.01m;
    private const decimal oneMicroUsd = 0.000001m;
    private const long oneMtok = 1_000_000;
    private const long promptCharsPerMtok = 2_000_000;

    private static readonly DateOnly today = new(2026, 10, 15);
    private static readonly ModelPrices free = new(0m, 0m, 0m, 0m, 0m);

    private readonly TestDatabase db = new();
    private readonly UsageStore usage;
    private readonly BudgetEntry budget;

    public BudgetTests() {
        usage = new(db.Connection);
        budget = new(db.Connection);
    }

    public enum Pricing {
        Known,
        Free,
        InputOnly,
        Unknown,
    }

    public static TheoryData<decimal> OutOfRangeAmounts() => [-1m, AppConfigValidator.MaxAmountUsd + oneMicroUsd];

    public static TheoryData<decimal, int, decimal> HistoryCosts() => new() {
        { 0.01m, 10, AdUsd },
        { 0.10m, 2, 0.05m },
    };

    public static TheoryData<bool, decimal> AdCosts() => new() {
        { false, AdUsd },
        { true, BatchAdUsd },
    };

    public static TheoryData<decimal?, Pricing, decimal, DateOnly, double[], DateOnly, bool> AllowedCases() => new() {
        { inFlightUsd + AdUsd, Pricing.Known, inFlightUsd, today, [], today, false },
        { AdUsd + CacheWriteUsd, Pricing.Known, 0m, today, [], today, false },
        { inFlightUsd + AdUsd + oneMicroUsd, Pricing.Known, inFlightUsd, today, [], today, true },
        { 0.10m, Pricing.Known, 0.05m, today, [0.05], today, false },
        { 0m, Pricing.Known, 0m, today, [], today, false },
        { 0.10m, Pricing.Known, AppConfigValidator.MaxAmountUsd, today, [], today, false },
        { 1m, Pricing.Free, 0m, today, [1.0], today, true },
        { 0m, Pricing.InputOnly, 0m, today, [], today, false },
        { 10m, Pricing.Unknown, 0m, today, [], today, false },
        { null, Pricing.Unknown, 0m, today, [], today, true },
        { 1m, Pricing.Known, 0m, new DateOnly(2026, 9, 30), [5.0], new DateOnly(2026, 10, 1), true },
        { 1m, Pricing.Known, 0m, new DateOnly(2027, 1, 1), [5.0], new DateOnly(2026, 12, 31), true },
        { 1.5m + AdUsd + CacheWriteUsd, Pricing.Known, 0m, new DateOnly(2026, 10, 1), [0.5, 1.0], today, false },
        { 1.5m + AdUsd + CacheWriteUsd + oneMicroUsd, Pricing.Known, 0m, new DateOnly(2026, 10, 1), [0.5, 1.0], today, true },
    };

    public static TheoryData<decimal?, bool, decimal, bool> OverLimitCases() => new() {
        { AdUsd + CacheWriteUsd + oneMicroUsd, true, AdUsd + oneMicroUsd, true },
        { AdUsd + CacheWriteUsd + oneMicroUsd, true, AdUsd, false },
        { 10m, false, AdUsd, false },
        { null, true, AdUsd, false },
        { AdUsd + CacheWriteUsd, true, 1m, false },
    };

    public void Dispose() => db.Dispose();

    [Theory]
    [MemberData(nameof(AllowedCases))]
    public void ShouldStopCalls_WhenSpendEqualsLimit(
        decimal? limit, Pricing pricing, decimal reserved, DateOnly spentFrom, double[] spent, DateOnly day, bool expected) {
        for (int index = 0; index < spent.Length; index++) {
            Spend(spentFrom.AddDays(index), spent[index]);
        }

        bool allowed = budget.Allowed(Config(limit), PricesOf(pricing), day, reserved, AdUsd);

        Assert.Equal(expected, allowed);
    }

    [Theory]
    [MemberData(nameof(OverLimitCases))]
    public void ShouldFlagCallOverLimit_WhenCallAndCacheWriteReachLimit(
        decimal? limit, bool priced, decimal typicalUsd, bool expected) {
        bool exceeds = BudgetEntry.ExceedsLimit(Config(limit), priced ? Prices : null, AdUsd, typicalUsd);

        Assert.Equal(expected, exceeds);
    }

    [Theory]
    [MemberData(nameof(OutOfRangeAmounts))]
    public void ShouldRejectReservation_WhenOutsideAmountRange(decimal reserved) {
        ArgumentOutOfRangeException refused = Assert.Throws<ArgumentOutOfRangeException>(
            () => budget.Allowed(Config(0.10m), Prices, today, reserved, AdUsd));

        Assert.StartsWith("reserved_usd must be between 0 and 1000000 USD", refused.Message, StringComparison.Ordinal);
    }

    [Theory]
    [MemberData(nameof(OutOfRangeAmounts))]
    public void ShouldRejectCallEstimate_WhenOutsideAmountRange(decimal callUsd) {
        ArgumentOutOfRangeException refused = Assert.Throws<ArgumentOutOfRangeException>(
            () => budget.Allowed(Config(0.10m), Prices, today, 0m, callUsd));

        Assert.StartsWith("call_usd must be between 0 and 1000000 USD", refused.Message, StringComparison.Ordinal);
    }

    [Theory]
    [MemberData(nameof(Affordable), MemberType = typeof(BudgetGolden))]
    public void ShouldEqualGolden_WhenCountingAffordableAds(decimal spent, decimal limit, decimal perAd, int count) {
        Spend(today, (double)spent);

        int? affordable = budget.AffordableCount(Config(limit), Prices, today, perAd);

        Assert.Equal(count, affordable);
    }

    [Fact]
    public void ShouldRejectPerAdCost_WhenNegative() {
        ArgumentOutOfRangeException refused = Assert.Throws<ArgumentOutOfRangeException>(
            () => budget.AffordableCount(Config(0.10m), Prices, today, -1m));

        Assert.StartsWith("per_ad_usd must be between", refused.Message, StringComparison.Ordinal);
    }

    [Theory]
    [MemberData(nameof(AdCosts))]
    public void ShouldEqualGolden_WhenEstimatingAdCost(bool batch, decimal expected) {
        decimal estimate = budget.EstimateAdCost(Prices, batch, today);

        Assert.Equal(expected, estimate);
    }

    [Fact]
    public void ShouldPricePromptAndMaxOutput_WhenEstimatingCall() {
        decimal estimate = budget.EstimateCallCost(Prices, promptCharsPerMtok, oneMtok, today);

        Assert.Equal(Prices.Input + Prices.Output, estimate);

        Spend(today.AddDays(-3), 0.10, 1);
        Spend(today.AddDays(-2), 0.30, 3);

        Assert.Equal(0.10m, budget.EstimateAdCost(Prices, false, today));
    }

    [Fact]
    public void ShouldReserveAtLeastAdCost_WhenPromptIsShort() {
        decimal estimate = budget.EstimateCallCost(Prices, 0, 0, today);

        Assert.Equal(AdUsd, estimate);
    }

    [Theory]
    [MemberData(nameof(HistoryCosts))]
    public void ShouldUseHigherCost_WhenHistoryIsKnown(decimal cost, int checkedAds, decimal expected) {
        Spend(today.AddDays(-3), (double)cost, checkedAds);

        decimal estimate = budget.EstimateAdCost(Prices, false, today);

        Assert.Equal(expected, estimate);
    }

    private static ModelPrices? PricesOf(Pricing pricing) => pricing switch {
        Pricing.Known => Prices,
        Pricing.Free => free,
        Pricing.InputOnly => new ModelPrices(1m, 0m, 0m, 0m, 0m),
        _ => null,
    };

    private static AppConfig Config(decimal? limit) => new() {
        Profile = new ProfileRef("profile.yaml"),
        Model = new ModelConfig { MonthlyLimitUsd = limit },
    };

    private void Spend(DateOnly day, double cost, int checkedAds = 0) =>
        usage.Add(day, new UsageCounts(Calls: 1, InputTokens: 100, OutputTokens: 20, CostUsd: cost, AdsChecked: checkedAds));
}
