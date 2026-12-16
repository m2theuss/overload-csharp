using Microsoft.EntityFrameworkCore;
using overload.Common.Converters;
using overload.Data;
using overload.Exceptions;
using System.Text.Json.Serialization;
using overload.Extensions.Configurations;
using Microsoft.Extensions.Diagnostics.HealthChecks;
using overload.HealthChecks;
using StackExchange.Redis;

DotNetEnv.Env.Load();
var builder = WebApplication.CreateBuilder(args);
builder.AddJwtAuthentication();

builder.Services.AddHttpClient();

builder.Services.AddHealthChecks()
    .AddCheck("self-api", ()=> HealthCheckResult.Healthy("API is ok"))
    .AddCheck<DatabaseHelthCheck>("main-database");

builder.Services.AddControllers()
    .ConfigureApiBehaviorOptions(options =>
    {
        // 1. Tell ASP.NET Core NOT to automatically send a 400 response
        options.SuppressModelStateInvalidFilter = false;
    })
    .AddJsonOptions(options =>
        {
            options.JsonSerializerOptions.Converters.Add(new SafeDateOnlyConverter());
            options.JsonSerializerOptions.Converters.Add(new JsonStringEnumConverter());
        }
    );

builder.Services.AddCors(options =>
{
    options.AddPolicy("AllowAll", policy =>
    {
        policy.AllowAnyOrigin()
              .AllowAnyMethod()
              .AllowAnyHeader();
    });
});

var connectionString = builder.Configuration.GetConnectionString("PostgresConnection");
builder.Services.AddDbContext<MyContext>(options =>
    options.UseNpgsql(connectionString)
);

builder.Services.AddSingleton<IConnectionMultiplexer>(e =>
{
    var connectionRedisString = builder.Configuration.GetConnectionString("RedisConnection");
    return ConnectionMultiplexer.Connect(connectionRedisString!);
});



builder.Services.AddExceptionHandler<GlobalExceptionHandler>();
builder.Services.AddProblemDetails();
builder.Services.AddDependencies();
var app = builder.Build();
app.UseExceptionHandler();
using (var scope = app.Services.CreateScope())
{
    var dbContext = scope.ServiceProvider.GetRequiredService<MyContext>();
    dbContext.Database.Migrate();
}
app.UseCors("AllowAll");
app.UseAuthentication();
app.UseAuthorization();
// app.UseHealthChecks("/health"); just for example, this way is a few unsafe since its the old version
app.MapHealthChecks("/health"); // intentionally without ".RequiredAuth..."
app.MapControllers();
app.Run();
