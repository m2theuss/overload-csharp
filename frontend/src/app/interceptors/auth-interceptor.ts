import { HttpErrorResponse, HttpInterceptorFn } from '@angular/common/http';
import { inject } from '@angular/core';
import { AuthService } from '../core/login-service';
import { catchError, throwError } from 'rxjs';

export const authInterceptor: HttpInterceptorFn = (req, next) => {
  let authService = inject(AuthService);
  let clonedReq = req.clone();
  if(authService.isLogged()){
    clonedReq = req.clone({
      setHeaders: {
        Authorization: `Bearer ${authService.getToken()}`
      }
    })
  }
  return next(clonedReq).pipe(
    catchError((error:HttpErrorResponse) => {
      if(error.status === 401){
        authService.logout();
      }
      return throwError(() => error)
    }
  )
  );
};
