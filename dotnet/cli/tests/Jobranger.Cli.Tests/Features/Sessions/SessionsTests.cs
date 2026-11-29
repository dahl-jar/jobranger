using Jobranger.Messaging.Channels;
using SessionsEntry = Jobranger.Cli.Features.Sessions.Sessions;

namespace Jobranger.Cli.Tests.Features.Sessions;

public sealed class SessionsTests {
    private static readonly ChannelId channel = new(SessionVector.Text("channel"));

    [Fact]
    public void ShouldReproducePairTag_WhenCodeComesFromSessionV1() {
        byte[] tag = SessionsEntry.PairTag(SessionVector.Text("pair_code"), channel);

        Assert.Equal(SessionVector.Bytes("pair_tag"), tag);
    }
}
