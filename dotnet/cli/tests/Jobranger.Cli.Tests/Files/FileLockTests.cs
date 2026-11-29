using System.Runtime.Versioning;
using Jobranger.Cli.Files;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging;
using Microsoft.Extensions.Logging.Abstractions;

namespace Jobranger.Cli.Tests.Files;

[UnsupportedOSPlatform("windows")]
public sealed class FileLockTests : IDisposable {
    private static readonly ILogger logger = NullLogger.Instance;

    private readonly TempDir temp = new();

    public void Dispose() => temp.Dispose();

    [Fact]
    public void ShouldBlockPythonLock_WhenDotnetHoldsLock() {
        string path = Path.Combine(temp.Path, "state", "run.lock");
        using FileLock? held = FileLock.TryAcquire(path, logger);

        using PythonLock python = PythonLock.TryAcquire(path);
        string reverse = temp.File("run.lock");
        using PythonLock pythonHolder = PythonLock.TryAcquire(reverse);

        using FileLock? refused = FileLock.TryAcquire(reverse, logger);

        Assert.Equal((PythonLock.Blocked, PythonLock.Held, true), (python.State, pythonHolder.State, refused is null));
    }
}
