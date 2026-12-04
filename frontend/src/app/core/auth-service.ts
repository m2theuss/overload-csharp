import { HttpClient, HttpHeaderResponse, HttpHeaders } from '@angular/common/http';
import { inject, Service } from '@angular/core';

@Service()
export class AuthService {
    readonly http = inject(HttpClient)
    login(){
        const httpOptions = {
            headers: new HttpHeaders({'Content-Type': 'application/json'})
        }
        this.http.post("http://localhost:5071/api/auth/login", 
            {email:"jowhn.doe@example.co1m.br.com",password:"12345672"})
            .subscribe(item => (console.log(item)));
    }
}
