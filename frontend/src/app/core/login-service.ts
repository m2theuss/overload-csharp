import { HttpClient, HttpErrorResponse, HttpHeaderResponse, HttpHeaders, HttpResponse } from '@angular/common/http';
import { inject, Service } from '@angular/core';
import { Router } from '@angular/router';
import { catchError, map, Observable, tap, throwError } from 'rxjs';

export type LoginRequest = {
    username?:string,
    email?:string,
    password?:string,
};
export type tokenValue = {
    token:string
}
const PostLoginUrl = "http://localhost:5071/api/auth/login";
@Service()
export class AuthService {
    readonly http = inject(HttpClient);
    private router = inject(Router);
    readonly KEY = "token";
    login(credentials: LoginRequest):Observable<string>{
        return this.http.post<tokenValue>(PostLoginUrl, credentials).pipe(
            tap({
                next: response => localStorage.setItem(this.KEY, response.token),
            }),
            map(value => value.token)
            ,
            catchError((error: HttpErrorResponse)=>{
                let message = "Error happen"
                if(error.status === 401){
                    message = "Invalid credentials"
                }
                return throwError(() => new Error(message))
            })
        )
    }
    clearToken(){
        localStorage.removeItem(this.KEY); 
    }
    logout(){
        this.clearToken();
        this.router.navigate(["/login"]);
    }
    getToken():string | null{
        return localStorage.getItem(this.KEY);
    }
    isLogged():boolean{
        let posibleToken = this.getToken();
        if(posibleToken != undefined){
            let jwtValues: string[] = posibleToken.split(".");
            if(jwtValues.length == 3) return true;
        }
        return false;
    }
}
