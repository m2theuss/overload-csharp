namespace overload.Controllers;

using System.Net;
using Microsoft.AspNetCore.Http.HttpResults;
using Microsoft.AspNetCore.Mvc;
using overload.Entities;
using overload.Exceptions;
using overload.Services;
using overload.Services.Shared;
using Microsoft.AspNetCore.Authorization;

[Route("api/[controller]")]
[ApiController]
public class UserController(IUserService _userService) : ControllerBase
{
    [HttpGet]
    public IActionResult Hello()
    {
        return Ok(new {message = "Overload - Workout Tracker v1.0"});
    }
    [HttpPost]
    public async Task<ActionResult<string>> AddUser([FromBody]User user)
    {
        Result<string> result = await _userService.createAsync(user);
        if (!ModelState.IsValid)
        {
            return BadRequest(ModelState);
        }
        if(result.IsOk){
            return Ok(new {Message = "User created"});  
        }
        int status = result.Code switch
        {
            ErrorCode.UsernameOrEmailAlreadyExist => 400,
            _ => 500
        };
        string errorDetails = string.Join(", ", result.ErrorsList);
        return Problem(
            title: result.Title,
            statusCode: status,
            detail: errorDetails
        );
    }
    [Authorize]
    [HttpGet("info")]
    public IActionResult getInfo()
    {
        string name = User.FindFirst("username")?.Value!;
        string id = User.FindFirst("id")?.Value!;
        if(name == null){
            return BadRequest();
        }
        return Ok(new UserInfoResult(name,id));
    }
    
}
public struct UserInfoResult
{
    public string Username{get;set;}
    public string Id{get;set;}
    public UserInfoResult(string name, string id)
    {
        Username = name;
        Id = id;
    }
}