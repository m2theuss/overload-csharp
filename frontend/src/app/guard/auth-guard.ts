import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';
import { AuthService } from '../core/login-service';

export const authGuard: CanActivateFn = (route, state) => {
  let router = inject(Router)
  let authService = inject(AuthService);
  if(authService.isLogged()) return true;

  authService.clearToken();
  return router.createUrlTree(['/login']);};
