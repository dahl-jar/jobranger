using System.Buffers.Text;
using System.Security.Cryptography;
using System.Text;
using Jobranger.Relay.Core.Limits;
using Jobranger.Relay.Core.Tests.Mocks;
using Jobranger.Relay.Core.Tokens;
using Microsoft.Extensions.Time.Testing;

namespace Jobranger.Relay.Core.Tests.Tokens;

public sealed class ChannelHandleTests {
    private static readonly TimeSpan handleLifetime = TimeSpan.FromMinutes(5);
    private const string grant = "grant-one";

    private static readonly TimeSpan ticketLifetime = TimeSpan.FromDays(90);

    private readonly FakeTimeProvider time = new();
    private readonly byte[] key = RandomNumberGenerator.GetBytes(RelayLimits.MinHandleKeyBytes);
    private readonly ChannelHandle handles;

    public ChannelHandleTests() {
        handles = new ChannelHandle(new HandleKeys(key, null), time);
    }

    [Fact]
    public void ShouldRejectHandleWithTamperedChannel() {
        string[] parts = handles.SignCli(ChannelIds.One, time.GetUtcNow() + handleLifetime).Split('.');
        string payload = Encoding.UTF8.GetString(Base64Url.DecodeFromChars(parts[0]))
            .Replace(ChannelIds.One.Value, ChannelIds.Two.Value, StringComparison.Ordinal);
        string tampered = $"{Base64Url.EncodeToString(Encoding.UTF8.GetBytes(payload))}.{parts[1]}";

        HandleClaims? claims = handles.Verify(tampered);

        Assert.Null(claims);
    }

    [Fact]
    public void ShouldRejectHandleAtItsExpiry() {
        string handle = handles.SignCli(ChannelIds.One, time.GetUtcNow() + handleLifetime);
        time.Advance(handleLifetime);

        HandleClaims? claims = handles.Verify(handle);

        Assert.Null(claims);
    }

    [Fact]
    public void ShouldNotAcceptTicketAsHandle() {
        string ticket = handles.SignTicket(ChannelIds.One, time.GetUtcNow() + ticketLifetime, grant);

        HandleClaims? claims = handles.Verify(ticket);

        Assert.Null(claims);
    }
}
