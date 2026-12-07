import { Component, inject, signal } from '@angular/core';
import {FormsModule} from '@angular/forms';
import { AuthService } from '../../../core/login-service';
import { LoginRequest } from '../../../core/login-service';
import { Router } from '@angular/router';
@Component({
  imports: [FormsModule],
  selector: 'app-user-login-form',
  styleUrl: './user-login-form.scss',
  templateUrl: './user-login-form.html',
})
export class UserLoginForm {
  http = inject(AuthService);
  private router = inject(Router);
  payload:LoginRequest = {username: "", password: "" };
  message = signal('');
  shouldShow = signal(false);
  onSubmit(){ 
    if(this.payload.password != "" || this.payload.username != ""){
      this.http.login(
        this.payload
      ).subscribe({
        next: () => this.router.navigate(['/home']),
        error: (error:Error) => {this.message.set(error.message); this.shouldShow.set(true)}
      })
    }
  }
}
