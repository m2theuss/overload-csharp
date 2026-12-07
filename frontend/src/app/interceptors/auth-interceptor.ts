import { HttpInterceptorFn } from '@angular/common/http';
import { inject } from '@angular/core';
import { AuthService } from '../core/login-service';

export const authInterceptor: HttpInterceptorFn = (req, next) => {
  let authService = inject(AuthService);
  if(authService.isLogged()){
    req.headers.set("Authorization: Bearer ", authService.getToken()!);
  }
  return next(req);
};
