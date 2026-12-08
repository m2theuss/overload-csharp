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
  requestDto: LoginRequest = {
    username: "",
    password: ""
  }
  onSubmit(){

    if(this.loginForm.controls.identifier.value != "" && this.loginForm.controls.password.value != ""){
      this.requestDto.username = this.loginForm.controls.identifier.value!;
      this.requestDto.password = this.loginForm.controls.password.value!;

      this.auth.login(this.requestDto).subscribe(
        {
          next: () => this.router.navigate(["/home"]),
          error: () => alert("algo deu errado")
        }
      )
    }
  }
}
