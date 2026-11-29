using System.Runtime.Versioning;
using System.Text;
using Jobranger.Cli.Platform;
using Jobranger.Cli.Tests.Mocks;

namespace Jobranger.Cli.Tests.Platform;

[UnsupportedOSPlatform("windows")]
public sealed class ChildProcessRunnerTests : IDisposable {
    private const int outputLimit = 1000;

    private static readonly TimeSpan longDeadline = TimeSpan.FromSeconds(20);

    private readonly ChildProcessRunner runner = new();
    private readonly TempDir temp = new();

    public void Dispose() => temp.Dispose();

    [Fact]
    public async Task ShouldPassOnlyGivenVariables_WhenStartingChild() {
        ChildRequest request = Request("/usr/bin/env", []) with {
            Environment = new Dictionary<string, string> { ["KEPT"] = "1" },
        };

        ChildExit exit = await runner.RunAsync(request, TestContext.Current.CancellationToken);

        Assert.Equal("KEPT=1\n", Encoding.UTF8.GetString(exit.Output));
    }

    private ChildRequest Request(string program, IReadOnlyList<string> arguments) => new(
        program, arguments, new Dictionary<string, string>(), temp.Path, ReadOnlyMemory<byte>.Empty, outputLimit, longDeadline);
}
