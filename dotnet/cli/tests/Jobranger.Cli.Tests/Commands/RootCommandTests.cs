using System.Runtime.Versioning;
using Jobranger.Cli.Commands;
using Jobranger.Cli.Tests.Mocks;
using Jobranger.Cli.Text;
using RootCommand = Jobranger.Cli.Commands.RootCommand;

namespace Jobranger.Cli.Tests.Commands;

[UnsupportedOSPlatform("windows")]
public sealed class RootCommandTests {
    [Fact]
    public async Task ShouldReturnUsageCode_WhenParseFails() {
        using RecordingConsole console = new();
        RootCommand root = CommandFixtures.CreateRoot(console, Locales.English);
        EnglishMessages english = new();

        int code = await root.RunAsync(["--no-such-option"], TestContext.Current.CancellationToken);

        Assert.Equal(CliExitCodes.Usage, code);
        Assert.Empty(console.Output);
        Assert.Contains(english.UnknownArgument("--no-such-option"), console.Errors, StringComparison.Ordinal);
        Assert.EndsWith(english.HelpHint(RootCommand.ProgramName), console.Errors.TrimEnd(), StringComparison.Ordinal);
    }

    [Fact]
    public async Task ShouldReturnUsageCode_WhenGroupHasNoSubcommand() {
        using RecordingConsole console = new();
        RootCommand root = CommandFixtures.CreateRoot(console, Locales.English);

        int code = await root.RunAsync([ConfigCommand.CommandName], TestContext.Current.CancellationToken);

        Assert.Equal(CliExitCodes.Usage, code);
        Assert.Contains(new EnglishMessages().InvalidArguments, console.Errors, StringComparison.Ordinal);
    }
}
