using Jobranger.Relay.Core.Pairing;
using Jobranger.Relay.Core.Tests.Mocks;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Relay.Core.Tests.Pairing;

public sealed class PairedChannelsTests {
    private const int capacity = 2;

    private static readonly TimeSpan oneDay = TimeSpan.FromDays(1);

    private readonly FakeTimeProvider time = new();
    private readonly PairedChannels paired;

    public PairedChannelsTests() {
        paired = new PairedChannels(time, capacity);
    }

    [Fact]
    public void ShouldEvictLeastRecentlyUsedChannelWhenFull() {
        paired.Record(ChannelIds.One);
        time.Advance(oneDay);
        paired.Record(ChannelIds.Two);
        time.Advance(oneDay);
        paired.Touch(ChannelIds.One);

        paired.Record(ChannelIds.Three);

        Assert.Equal(
            (true, false, true),
            (paired.Touch(ChannelIds.One), paired.Touch(ChannelIds.Two), paired.Touch(ChannelIds.Three)));
    }

}
