using System.Text;
using Jobranger.Cli.Features.Sessions;
using Jobranger.Cli.Tests.Mocks;
using Jobranger.Messaging.Channels;
using Jobranger.Messaging.Envelopes;
using Microsoft.Extensions.Time.Testing;
using NSec.Cryptography;
using SessionsEntry = Jobranger.Cli.Features.Sessions.Sessions;

namespace Jobranger.Cli.Tests.Features.Sessions;

public sealed class SessionTableTests : IDisposable {
    private const string channelValue = "QzATLaCZ1ciBwANAgYReA3Np4WJ48r7ZPzlZsVwdxSQ";
    private const string frame = "{\"type\":\"ping\"}";

    private readonly Key cliStatic = Key.Create(KeyAgreementAlgorithm.X25519);
    private readonly FakeBrowserPeer peer = new();
    private readonly SessionsEntry sessions;

    public SessionTableTests() {
        sessions = new SessionsEntry(cliStatic, new ChannelId(channelValue), new FakeTimeProvider());
    }

    public void Dispose() {
        sessions.Dispose();
        peer.Dispose();
        cliStatic.Dispose();
    }

    [Fact]
    public void ShouldRefuseSeal_WhenConfirmedSessionIsHeld() {
        Complete(CommitRoute.Hold);

        Assert.Throws<InvalidOperationException>(() => sessions.Seal(peer.Sid, Encoding.UTF8.GetBytes(frame)));
    }

    [Fact]
    public void ShouldRefuseEstablish_WhenSessionWasOffered() {
        Complete(CommitRoute.Offer);

        Assert.Throws<InvalidOperationException>(() => sessions.Establish(peer.Sid));
    }

    private static CommitRoute Offer(HelloSteps.Commit commit) => CommitRoute.Offer;

    private void Offered(CommitRoute route) {
        SessionUpdate offered = sessions.Receive(Hello(peer.Commit()), _ => route);
        peer.ReadOffer(Assert.Single(offered.Replies).Ciphertext);
    }

    private void Complete(CommitRoute route) {
        Offered(route);
        _ = sessions.Receive(Hello(peer.Reveal()), Offer);
        _ = sessions.Receive(Hello(peer.Confirm()), Offer);
    }

    private Envelope Hello(string step) => new(1, channelValue, peer.Sid, 0, SessionsEntry.HelloKind, step);
}
