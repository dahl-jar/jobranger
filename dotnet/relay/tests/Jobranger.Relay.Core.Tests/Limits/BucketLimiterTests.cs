using System.Threading.RateLimiting;
using Jobranger.Relay.Core.Limits;
using Jobranger.Relay.Core.Tests.Mocks;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Relay.Core.Tests.Limits;

public sealed class BucketLimiterTests : IDisposable {
    private const int burst = 5;
    private const int refill = 1;

    private static readonly TimeSpan period = TimeSpan.FromSeconds(30);
    private static readonly TimeSpan partPeriod = TimeSpan.FromSeconds(10);

    private readonly FakeTimeProvider time = new();
    private readonly BucketLimiter limiter;

    public BucketLimiterTests() {
        limiter = new BucketLimiter(burst, refill, period, time);
    }

    [Fact]
    public void ShouldRefillOneTokenEachPeriod() {
        limiter.Take(burst);
        time.Advance(period);
        limiter.Take(refill);

        using RateLimitLease lease = limiter.AttemptAcquire();
        time.Advance(period * 10);
        limiter.Take(burst);
        using RateLimitLease capped = limiter.AttemptAcquire();

        Assert.False(lease.IsAcquired);
        Assert.False(capped.IsAcquired);
    }

    [Fact]
    public void ShouldNotBeIdleWhileBucketIsBelowBurst() {
        limiter.Take(1);
        time.Advance(period - TimeSpan.FromSeconds(1));

        TimeSpan? idle = limiter.IdleDuration;

        Assert.Null(idle);
    }

    public void Dispose() => limiter.Dispose();
}
