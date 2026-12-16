namespace overload.Services;

using System.Reflection.Metadata.Ecma335;
using Microsoft.EntityFrameworkCore;
using overload.Data;
using overload.DTOs;
using overload.Entities;
using overload.Services.Shared;
using overload.Utils;
using StackExchange.Redis;
using BC = BCrypt.Net.BCrypt;


public interface IAuthService{
    public Task<Result<Dictionary<string,object>>> LoginAsync(UserDto userDto);
    public Task<string?> RefreshTokenAsync(string tokenValue);
    public bool UserInfo();
}
public class AuthService(MyContext _myContext, IJwtUtils _jwtUtils, IConnectionMultiplexer multiplexer) : IAuthService{
    private readonly IDatabase _redis = multiplexer.GetDatabase();
    private const int AccessTokenTtlInMinutes = 1;
    private const string IdClaimType = "id";
    private const string UsernameClaimType = "username";
 
    public async Task<Result<Dictionary<string,object>>> LoginAsync(UserDto userDto){
        bool emailHasContent = !string.IsNullOrEmpty(userDto.Email);
        bool usernameHasContent = !string.IsNullOrEmpty(userDto.Username);
        if((emailHasContent && usernameHasContent) || (!emailHasContent && !usernameHasContent)){
            return Result<Dictionary<string,object>>.Error("Conflict","Please provinder either a e-mail or username",ErrorCode.InvalidData);
        }
        User? userResult;
        if(emailHasContent){
            userResult = await _myContext.users.FirstOrDefaultAsync(e => e.Email == userDto.Email);
        }else{
            userResult = await _myContext.users.FirstOrDefaultAsync(e => e.Username == userDto.Username);
        }

        if(userResult != null){
            if(BC.Verify(userDto.Password, userResult.Password)){
                var accessToken = _jwtUtils.generateJwtToken(userResult, AccessTokenTtlInMinutes); // this is five minutes
                var refreshToken =  _jwtUtils.generateJwtToken(userResult, 21600); //this is nearly to 15 days in minutes
                if(accessToken != null && refreshToken != null)
                {
                    var tokens = new Dictionary<string, object>
                    {
                        { "accessToken", accessToken },
                        { "refreshToken", refreshToken }
                    };
                    SaveRefreshToken(_jwtUtils.FindValue(refreshToken, UsernameClaimType), refreshToken);
                    return Result<Dictionary<string, object>>.OkWithData(tokens);
                }
                return Result<Dictionary<string,object>>.Error("Internal error", "Some problem happen when try to generete the token",ErrorCode.InternalError);
            }
        }
        return Result<Dictionary<string,object>>.Error("Bad Credentials", "Some credentials are incorrect", ErrorCode.BadCredentials);
    }
    private void SaveRefreshToken(string key, string refreshToken){
        if(string.IsNullOrEmpty(key) && string.IsNullOrEmpty(refreshToken)){
            return;
        }
        _redis.StringSetAsync(key, refreshToken, GetExpTimeFromToken(refreshToken));
    }
    private TimeSpan GetExpTimeFromToken(string token){
        var jwtUnixExpTime = (long)Convert.ToDouble(_jwtUtils.FindValue(token, "exp"));
        var tsSec = TimeSpan.FromSeconds(jwtUnixExpTime - DateTimeOffset.UtcNow.ToUnixTimeSeconds());
        return TimeSpan.FromMinutes(tsSec.TotalMinutes);
    }
    public async Task<string?> RefreshTokenAsync(string tokenValue){
        if(_jwtUtils.validateJwtToken(tokenValue) == null){
            return null;
        };
        var username = _jwtUtils.FindValue(tokenValue, UsernameClaimType);
        Console.WriteLine(_redis.StringGetAsync(username).ToString());

        string? redisResult = await _redis.StringGetAsync(username);
        if(redisResult is null){
            return null;
        }
        var id = Int32.Parse(_jwtUtils.FindValue(tokenValue, IdClaimType));
            return _jwtUtils.generateJwtToken(new User{
                Username = username,
                Id = id
            }, AccessTokenTtlInMinutes);
    }
    public bool UserInfo()
    {
        return true;
    }
}