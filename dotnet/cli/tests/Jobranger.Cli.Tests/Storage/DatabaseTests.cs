using System.Diagnostics;
using System.Runtime.Versioning;
using Jobranger.Cli.Files;
using Jobranger.Cli.Storage;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Data.Sqlite;
using Microsoft.Extensions.Logging.Abstractions;

namespace Jobranger.Cli.Tests.Storage;

[UnsupportedOSPlatform("windows")]
public sealed class DatabaseTests : IDisposable {
    private readonly TempDir temp = new();

    public void Dispose() => temp.Dispose();

    [Fact]
    public void ShouldCreatePrivateDatabase_WhenDirIsMissing() {
        string path = Path.Combine(temp.Path, "data", "jobranger", "jobranger.db");

        using SqliteConnection connection = Database.Open(path, NullLogger.Instance);

        UnixFileMode[] modes = [File.GetUnixFileMode(Path.GetDirectoryName(path)!), File.GetUnixFileMode(path)];
        Assert.Equal([FileModes.OwnerOnlyDir, FileModes.OwnerReadWrite], modes);
        connection.Dispose();
        File.SetUnixFileMode(path, FileModes.OwnerReadWrite | UnixFileMode.GroupRead | UnixFileMode.OtherRead);

        using SqliteConnection reopened = Database.Open(path, NullLogger.Instance);

        Assert.Equal(FileModes.OwnerReadWrite, File.GetUnixFileMode(path));
    }

    [Fact]
    public void ShouldRefuseOpen_WhenPathIsSymlink() {
        using TempDir outside = new();
        string target = outside.File("target.db");
        File.WriteAllText(target, "");
        string path = temp.File("jobranger.db");
        File.CreateSymbolicLink(path, target);

        PrivateFileException refused =
            Assert.Throws<PrivateFileException>(() => Database.Open(path, NullLogger.Instance));

        Assert.Equal("symbolic link", refused.Reason);
    }

    [Fact]
    public void ShouldKeepWriteLock_WhenSameProcessOpensDatabaseAgain() {
        string path = temp.File("jobranger.db");
        Database.Open(path, NullLogger.Instance).Dispose();
        using SqliteConnection holder = TestDatabase.OpenRaw(path);
        using SqliteTransaction held = holder.BeginTransaction(deferred: false);
        using SqliteConnection reopened = Database.Open(path, NullLogger.Instance);

        string refused = BeginImmediateInOtherProcess(path);

        Assert.Contains("database is locked", refused);
    }

    private static string BeginImmediateInOtherProcess(string path) {
        using Process process = Process.Start(new ProcessStartInfo("sqlite3", [path, "BEGIN IMMEDIATE;"]) {
            RedirectStandardError = true,
        })!;
        string error = process.StandardError.ReadToEnd();
        process.WaitForExit();
        return error;
    }
}
