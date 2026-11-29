using Jobranger.Messaging.Channels;
using Jobranger.Relay.Core.Nonces;
using Jobranger.Relay.Core.Tests.Mocks;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Relay.Core.Tests.Nonces;

public sealed class NonceStoreTests {
    private static readonly TimeSpan nonceLifetime = TimeSpan.FromSeconds(60);
    private static readonly TimeSpan justBeforeExpiry = TimeSpan.FromSeconds(59);
    private const string networkA = "198.51.100.0/24";
    private const string requesterA = "198.51.100.7";
    private const string requesterB = "198.51.100.8";
    private const string requesterC = "198.51.100.9";

    private readonly FakeTimeProvider time = new();
    private readonly NonceStore store;

    public NonceStoreTests() {
        store = new NonceStore(time);
    }

    [Fact]
    public void ShouldRefuseIssueWhenOutstandingLimitIsReached() {
        NonceStore small = new(time, maxOutstanding: 2);
        Issued(small);
        Issued(small);

        RelayNonce? third = small.IssueForNetwork(networkA);
        const int limit = 3;
        const int rounds = limit * 10;
        NonceStore cycling = new(time, maxOutstanding: limit);
        int refused = Enumerable.Range(0, rounds).Count(_ => cycling.IssueForNetwork(networkA) is not { } nonce || cycling.Consume(nonce.Value) != NonceOutcome.Valid);

        Assert.Equal((true, 0), (third is null, refused));
    }

    [Fact]
    public void ShouldFreeOneNetworkShareForEachConsumedNonce() {
        NonceStore shared = new(time, maxOutstanding: 10, maxPerNetwork: 2);
        RelayNonce first = shared.IssueForNetwork(networkA)!;
        shared.IssueForNetwork(networkA);
        shared.Consume(first.Value);
        (bool, bool) consumedOutcomes = (shared.IssueForNetwork(networkA) is null, shared.IssueForNetwork(networkA) is null);
        NonceStore expiring = new(time, maxOutstanding: 10, maxPerNetwork: 1);
        expiring.IssueForNetwork(networkA);
        time.Advance(nonceLifetime);
        bool expiredRefused = expiring.IssueForNetwork(networkA) is null;

        Assert.Equal(((false, true), false), (consumedOutcomes, expiredRefused));
        Assert.Equal(NonceOutcome.Valid, ChannelNonceAfterShareIsFreed(consumed: true));
        Assert.Equal(NonceOutcome.Valid, ChannelNonceAfterShareIsFreed(consumed: false));
        Assert.Equal(NonceOutcome.Expired, OldestNonceAfterOlderOneIsConsumed());
    }

    private NonceOutcome ChannelNonceAfterShareIsFreed(bool consumed) {
        NonceStore shared = new(time, maxOutstanding: 10, maxChannelNoncesPerNetwork: 2);
        RelayNonce first = shared.IssueForChannel(ChannelIds.One, requesterA, networkA)!;
        time.Advance(justBeforeExpiry);
        RelayNonce second = shared.IssueForChannel(ChannelIds.Two, requesterB, networkA)!;
        if (consumed) {
            shared.Consume(first.Value);
        } else {
            time.Advance(nonceLifetime - justBeforeExpiry);
        }

        shared.IssueForChannel(ChannelIds.Three, requesterA, networkA);

        return shared.Consume(second.Value);
    }

    private NonceOutcome OldestNonceAfterOlderOneIsConsumed() {
        NonceStore shared = new(time, maxOutstanding: 10, maxChannelNoncesPerNetwork: 2);
        RelayNonce consumed = shared.IssueForChannel(ChannelIds.One, requesterA, networkA)!;
        RelayNonce oldest = shared.IssueForChannel(ChannelIds.Two, requesterA, networkA)!;
        shared.Consume(consumed.Value);
        shared.IssueForChannel(ChannelIds.One, requesterB, networkA);
        shared.IssueForChannel(ChannelIds.One, requesterC, networkA);

        return shared.Consume(oldest.Value);
    }

    private static RelayNonce Issued(NonceStore nonces) =>
        nonces.IssueForNetwork(networkA) ?? throw new InvalidOperationException("nonce store refused an issue below its limit");
}
