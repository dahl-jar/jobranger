using System.Buffers.Text;
using System.Security.Cryptography;
using Jobranger.Messaging.Channels;
using Jobranger.Relay.Core.Limits;
using Jobranger.Relay.Core.Nonces;
using Jobranger.Relay.Core.Tests.Mocks;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Relay.Core.Tests.Limits;

[Collection(typeof(MemoryMeasurement))]
public sealed class RelayLimitsTests {
    private const long marginPercent = 105;

    [Fact]
    public void ShouldFitFullNonceStoreWithTombstonesInNonceBudget() {
        FakeTimeProvider time = new();
        long before = GC.GetTotalMemory(true);
        NonceStore store = new(time);

        int issued = FillWithOwnNetworkChannelNonces(store, 0);
        time.Advance(RelayLimits.NonceLifetime);
        store.Sweep();
        issued += FillWithOwnNetworkChannelNonces(store, RelayLimits.MaxOutstandingNonces);
        long held = GC.GetTotalMemory(true) - before;
        GC.KeepAlive(store);

        Assert.Equal(RelayLimits.MaxOutstandingNonces * 2, issued);
        Assert.InRange(held * marginPercent, 0, RelayLimits.NonceStoreBudgetBytes * 100);
    }

    private static int FillWithOwnNetworkChannelNonces(NonceStore store, int first) {
        int issued = 0;
        for (int index = first; index < first + RelayLimits.MaxOutstandingNonces; index++) {
            ChannelId channel = new(Base64Url.EncodeToString(SHA256.HashData(BitConverter.GetBytes(index))));
            if (store.IssueForChannel(channel, $"2001:db8:{index:x}:1::/64", $"2001:db8:{index:x}::/48") is not null) {
                issued++;
            }
        }

        return issued;
    }
}
