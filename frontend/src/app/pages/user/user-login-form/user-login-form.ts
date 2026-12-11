import { Component, inject, signal } from '@angular/core';
import {FormControl, FormGroup, FormsModule} from '@angular/forms';
import { ReactiveFormsModule } from '@angular/forms';
import { AuthService } from '../../../core/login-service';
import { LoginRequest } from '../../../core/login-service';
import { Router } from '@angular/router';
@Component({
  imports: [FormsModule,ReactiveFormsModule],
  selector: 'app-user-login-form',
  styleUrl: './user-login-form.scss',
  templateUrl: './user-login-form.html'
})
export class UserLoginForm {
  auth = inject(AuthService);
  router = inject(Router);
  loginForm = new FormGroup({
    identifier: new FormControl(''),
    password: new FormControl('')
  });
  onSubmit(){
    let identifier = this.loginForm.controls.identifier.value || "  ";
    let password = this.loginForm.controls.password.value || "";

    if(identifier != "" || password != ""){
      this.auth.login(this.populateLoginDto(identifier, password)).subscribe(
        {
          next: () => this.router.navigate(["/home"]),
          error: () => alert("algo deu errado")
        }
      )
    }
  }
  populateLoginDto(identifier: string | undefined, userPassword: string | undefined):LoginRequest{
    const emailRegex = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
    let dto: LoginRequest = {
      username: "",
      email: "",
      password: userPassword
    }
    if(identifier == undefined) {
      return dto; // returns empty
    };
    if(emailRegex.test(identifier)) { // if its true means that a email was sent
      dto.email = identifier
      return dto;
    }
    dto.username = identifier;
    return dto;
  }
}
