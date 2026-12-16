namespace overload.Controllers;
using Microsoft.AspNetCore.Mvc;
using overload.DTOs;
using overload.Services;
using overload.Services.Shared;
using overload.Utils;
using StackExchange.Redis;

[Route("api/[controller]")]
[ApiController]
public class AuthController(IAuthService _authService) : ControllerBase
{
    private const string REFRESH_TOKEN_KEY = "jwtrefresh";
    [HttpPost("login")]
    public async Task<IActionResult> UserLogin(UserDto userDto){
        var result = await _authService.LoginAsync(userDto);
        if (!result.IsOk)
        {
            var errorCode = result.Code switch
            {
                ErrorCode.InvalidData => 409,
                ErrorCode.BadCredentials => 401,
                _ => 500
            };
            return Problem(
                title: result.Title,
                detail: result.Detail,
                statusCode: errorCode
            );
        }
        Dictionary<string, object> dictResult =  result.Data!;

        var now = DateTimeOffset.Now;
        var cookieOpt = new CookieOptions{
            HttpOnly = true,
            Secure = true,
            Expires = now.AddDays(15)
        };

        string refreshToken = (string)dictResult.GetValueOrDefault("refreshToken")!;
        Response.Cookies.Append(REFRESH_TOKEN_KEY,  refreshToken, cookieOpt);

        string acessToken = (string)dictResult.GetValueOrDefault("acessToken")!;
        var structResult = new TokenResponse(acessToken, "Bearer");

        return Ok(structResult);
    }
    [HttpPost("refresh")]
    public async Task<IActionResult> Refresh(){
        if(Request.Cookies.TryGetValue(REFRESH_TOKEN_KEY, out string? tokenValue)){
            var result = await _authService.RefreshTokenAsync(tokenValue);
            if(result != null){
                return Ok(new TokenResponse{
                    Token= result!,
                    TokenType = "Bearer"
                });
            }
        }
        return Unauthorized();
    }

}