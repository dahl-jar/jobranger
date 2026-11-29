using Jobranger.Cli.Http;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Cli.Tests.Http;

public sealed class HostLimiterTests {
    private const string host = "jobs.example.test";
    private const int testTimeoutMs = 10_000;

    private readonly FakeTimeProvider time = new();
    private readonly HostLimiter limiter;

    public HostLimiterTests() {
        limiter = new HostLimiter(time);
    }

    [Theory(Timeout = testTimeoutMs)]
    [InlineData(host, 2, 1000)]
    [InlineData("www.finn.no", 1, 2000)]
    [InlineData("www.linkedin.com", 1, 3000)]
    [InlineData("pam-stilling-feed.nav.no", 4, 500)]
    public async Task ShouldSpaceRequests_WhenHostHasOwnRule(string ruleHost, int burst, int dueMs) {
        for (int request = 0; request < burst; request++) {
            await limiter.AcquireAsync(ruleHost, TestContext.Current.CancellationToken);
        }

        Task next = limiter.AcquireAsync(ruleHost, TestContext.Current.CancellationToken);

        Assert.Equal((false, true), await LimiterTiming.StateAroundAsync(time, next, TimeSpan.FromMilliseconds(dueMs)));
    }
}
