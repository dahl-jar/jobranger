using Jobranger.Messaging.Channels;
using Jobranger.Relay.Core.Pairing;
using Jobranger.Relay.Core.Tests.Mocks;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Relay.Core.Tests.Pairing;

public sealed class PairingStoreTests {
    private static readonly TimeSpan codeLifetime = TimeSpan.FromMinutes(10);
    private static readonly TimeSpan tombstoneEnd = TimeSpan.FromMinutes(20);
    private const int wrongGuessLimit = 5;
    private const string closeByClaim = "claim";
    private const string closeByBurn = "burn";
    private const string closeByExpiry = "expiry";
    private const string network = "198.51.100.0/24";

    private readonly FakeTimeProvider time = new();
    private readonly PairingStore store;

    public PairingStoreTests() {
        store = new PairingStore(time);
    }

    [Fact]
    public void ShouldClaimPendingPairingOnlyOnce() {
        PendingPairing pending = Started(store, ChannelIds.One);
        store.Claim(pending.Code);

        ClaimResult second = store.Claim(pending.Code);

        Assert.Equal(new ClaimResult(ClaimOutcome.Expired, null), second);
    }

    [Fact]
    public void ShouldBurnPairingCodeAfterFiveWrongGuesses() {
        PendingPairing burned = Started(store, ChannelIds.One);
        Guess(store, burned.Code, wrongGuessLimit);
        PendingPairing guessed = Started(store, ChannelIds.Two);
        Guess(store, guessed.Code, wrongGuessLimit - 1);

        (ClaimResult, ClaimResult) results = (store.Claim(burned.Code), store.Claim(guessed.Code));

        Assert.Equal((new ClaimResult(ClaimOutcome.Expired, null), new ClaimResult(ClaimOutcome.Claimed, ChannelIds.Two)), results);
    }

    [Fact]
    public void ShouldAnswerExpiredForCodeReplacedByNewerStart() {
        PendingPairing replaced = Started(store, ChannelIds.One);
        store.Start(ChannelIds.One, network);

        ClaimResult result = store.Claim(replaced.Code);

        Assert.Equal(new ClaimResult(ClaimOutcome.Expired, null), result);
    }

    [Theory]
    [InlineData(closeByClaim)]
    [InlineData(closeByBurn)]
    [InlineData(closeByExpiry)]
    public void ShouldFreeOneNetworkShareForEachClosedCode(string closing) {
        PairingStore shared = new(time, maxPending: 2, maxPendingPerNetwork: 2);
        PendingPairing first = Started(shared, ChannelIds.One);
        if (closing == closeByExpiry) {
            time.Advance(codeLifetime);
        }

        shared.Start(ChannelIds.Two, network);
        if (closing == closeByClaim) {
            shared.Claim(first.Code);
        } else if (closing == closeByBurn) {
            Guess(shared, first.Code, wrongGuessLimit);
        }

        (bool, bool) refused = (shared.Start(ChannelIds.Three, network) is null, shared.Start(new ChannelId("channel-four"), network) is null);

        Assert.Equal((false, true), refused);
    }

    [Fact]
    public void ShouldForgetPairingsStartedAtSameTime() {
        Started(store, ChannelIds.One);
        PendingPairing second = Started(store, ChannelIds.Two);
        time.Advance(tombstoneEnd);

        store.Sweep();
        ClaimResult result = store.Claim(second.Code);

        Assert.Equal(new ClaimResult(ClaimOutcome.WrongCode, null), result);
    }

    private static PendingPairing Started(PairingStore target, ChannelId channel) {
        PendingPairing? pending = target.Start(channel, network);
        Assert.NotNull(pending);
        return pending;
    }

    private static void Guess(PairingStore target, PairingCode code, int times) {
        for (int guess = 0; guess < times; guess++) {
            target.Claim(WrongVerifier(code));
        }
    }

    private static PairingCode WrongVerifier(PairingCode code) => code with { Verifier = Other(code.Verifier) };

    private static string Other(string part) => part == "BBBB" ? "CCCC" : "BBBB";
}
