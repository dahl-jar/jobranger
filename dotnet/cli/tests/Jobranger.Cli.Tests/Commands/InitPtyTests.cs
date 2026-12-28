using System.Collections;
using System.Runtime.Versioning;
using Jobranger.Cli.Commands;
using Jobranger.Cli.Files;
using Jobranger.Cli.Tests.Mocks;
using Jobranger.Cli.Text;

namespace Jobranger.Cli.Tests.Commands;

[UnsupportedOSPlatform("windows")]
public sealed class InitPtyTests : IDisposable {
    private const string ctrlC = "\x03";
    private const string enter = "\r";
    private const string secretKey = "sk-fake-echo-1234";
    private const string keyStart = "sk-fake";

    private static readonly EnglishMessages english = new();

    private readonly TempDir temp = new();
    private readonly Hashtable environment;
    private readonly Paths paths;

    public InitPtyTests() {
        environment = CommandFixtures.Environment(temp, Locales.English);
        paths = new Paths(environment);
    }

    public void Dispose() => temp.Dispose();

    [Fact]
    public async Task ShouldNotEchoKey_WhenKeyIsTyped() {
        await using PtyProcess pty = PtyProcess.Start(environment, InitCommand.CommandName);
        await pty.WaitForAsync(english.InitProvider);
        await pty.SendAsync(enter);
        await pty.WaitForAsync(english.InitApiKey);

        await pty.SendAsync(secretKey);
        await pty.SendAsync(ctrlC);
        await pty.WaitForExitAsync();

        Assert.Equal(RunCommandFixtures.Interrupted, pty.ExitCode);
        Assert.DoesNotContain(keyStart, pty.Transcript, StringComparison.Ordinal);
        Assert.DoesNotContain("*", pty.Transcript, StringComparison.Ordinal);
    }
}
