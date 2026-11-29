using System.Text;
using Jobranger.Cli.Http;
using static Jobranger.Cli.Tests.Mocks.ProviderFixtures;

namespace Jobranger.Cli.Tests.Http;

public sealed class ApiErrorsTests {
    [Fact]
    public void ShouldLeaveDetailOut_WhenItShowsTheKey() {
        byte[] body = Encoding.UTF8.GetBytes("{\"error\":{\"message\":\"bad key " + AnthropicKey + "\"}}");

        Assert.Null(ApiErrors.Detail(body, AnthropicKey));
    }
}
