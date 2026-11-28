using Microsoft.Extensions.Diagnostics.HealthChecks;
using overload.Data;

namespace overload.HealthChecks;

public class DatabaseHelthCheck(MyContext? _myContext) : IHealthCheck
{    
    public async Task<HealthCheckResult> CheckHealthAsync(HealthCheckContext context, CancellationToken cancellationToken = default)
    {
        try
        {
            var isAvailable = await _myContext!.Database.CanConnectAsync(cancellationToken);
            if (!isAvailable)
            {
                return HealthCheckResult.Unhealthy("Cannot connect to the database");
            }
                return HealthCheckResult.Healthy("The database is working propertly");
        } catch (Exception e)
        {
            return HealthCheckResult.Unhealthy($"Critical error when attempt connect to the database", exception: e);
        }
    }
}