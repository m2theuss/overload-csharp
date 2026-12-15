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
    public bool UserInfo();
}
public class AuthService(MyContext _myContext, IJwtUtils _jwtUtils, IConnectionMultiplexer multiplexer) : IAuthService{
    private readonly IDatabase _redis = multiplexer.GetDatabase();
 
    public async Task<Result<Dictionary<string,object>>> LoginAsync(UserDto userDto){
        bool emailHasContent = !string.IsNullOrEmpty(userDto.Email);
        bool usernameHasContent = !string.IsNullOrEmpty(userDto.Username);
        if((emailHasContent && usernameHasContent) || (!emailHasContent && !usernameHasContent)){
            return Result<Dictionary<string,object>>.Error("Conflict","Please provinder either a e-mail or username",ErrorCode.InvalidData);
        }
        User? userResult;
        if(emailHasContent){
            Console.Write(userDto.Email);
            userResult = await _myContext.users.FirstOrDefaultAsync(e => e.Email == userDto.Email);
        }else{
            userResult = await _myContext.users.FirstOrDefaultAsync(e => e.Username == userDto.Username);
        }

        if(userResult != null){
            if(BC.Verify(userDto.Password, userResult.Password)){
                var acessToken = _jwtUtils.generateJwtToken(userResult, 5); // this is five minutes
                var refreshToken =  _jwtUtils.generateJwtToken(userResult, 21600); //this is near to 15 days in minutes
                if(acessToken != null && refreshToken != null)
                {
                    var tokens = new Dictionary<string, object>
                    {
                        { "acessToken", acessToken },
                        { "refreshToken", refreshToken }
                    };
                    SaveRefreshToken(_jwtUtils.FindValue(refreshToken, "username"), refreshToken);
                    return Result<Dictionary<string, object>>.OkWithData(tokens);
                }
                return Result<Dictionary<string,object>>.Error("Internal error", "Some problem happen when try to generete the token",ErrorCode.InternalError);
            }
        }
        return Result<Dictionary<string,object>>.Error("Bad Credentials", "Some credentials are incorrect", ErrorCode.BadCredentials);
    }
    public void SaveRefreshToken(string key, string token){
        if(string.IsNullOrEmpty(key) && string.IsNullOrEmpty(token)){
            return;
        }
        _redis.StringSetAsync(key, token, GetExpTimeFromToken(token));
    }
    public TimeSpan GetExpTimeFromToken(string token){
        var jwtUnixExpTime = (long)Convert.ToDouble(_jwtUtils.FindValue(token, "exp"));
        var tsSec = TimeSpan.FromSeconds(jwtUnixExpTime - DateTimeOffset.UtcNow.ToUnixTimeSeconds());
        return TimeSpan.FromMinutes(tsSec.TotalMinutes);
    }
    public bool UserInfo()
    {
        return true;
    }
}