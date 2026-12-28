using Jobranger.Cli.Features.Runs;

namespace Jobranger.Cli.Tests.Mocks;

internal sealed class RecordingRunEvents : IRunEvents {
    public void Emit(RunEvent runEvent) {
    }
}
