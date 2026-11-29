using System.Collections;
using System.Diagnostics;
using System.Runtime.Versioning;
using Jobranger.Cli.Platform;
using Jobranger.Cli.Tests.Mocks;
using Microsoft.Extensions.Logging.Abstractions;

namespace Jobranger.Cli.Tests.Platform;

[UnsupportedOSPlatform("windows")]
[Collection(currentFolderCollection)]
public sealed class EditorProcessTests : IDisposable {
    private const string currentFolderCollection = "current folder";
    private const string pathVariable = "PATH";
    private const string editorName = "vi";
    private const string pathText = "from PATH";
    private const string currentText = "from current folder";
    private const UnixFileMode runnable = FileModes.OwnerOnlyDir;

    private readonly TempDir temp = new();
    private readonly EditorProcess process = new(new Hashtable());
    private readonly string startFolder = Directory.GetCurrentDirectory();

    public void Dispose() {
        Directory.SetCurrentDirectory(startFolder);
        temp.Dispose();
    }

    [Fact]
    public async Task ShouldOpenPathEditor_WhenCurrentFolderHasSameName() {
        string bin = Folder("bin");
        string current = Folder("current");
        WriteScript(bin, pathText);
        WriteScript(current, currentText);
        Directory.SetCurrentDirectory(current);
        Hashtable environment = new() { [pathVariable] = "." + Path.PathSeparator + bin };
        EditorRunner runner = new(environment, temp.File("state"), new EditorProcess(environment), NullLogger.Instance);

        string edited = await runner.EditAsync("old", ".md", TestContext.Current.CancellationToken);

        Assert.Equal(pathText, edited);
    }

    private static string WriteScript(string folder, string text) {
        string path = Path.Combine(folder, editorName);
        File.WriteAllText(path, $"#!/bin/sh\nprintf '{text}' > \"$1\"\n");
        File.SetUnixFileMode(path, runnable);
        return path;
    }

    private string Folder(string name) {
        string path = temp.File(name);
        Directory.CreateDirectory(path);
        return path;
    }

    [CollectionDefinition(currentFolderCollection, DisableParallelization = true)]
    public sealed class CurrentFolderRuns;
}
