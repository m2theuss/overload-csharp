import { Routes } from '@angular/router';
import { Home } from './pages/home/home';
import { authGuard } from './guard/auth-guard';

export const routes: Routes = [

    {
        path: '',
        canActivateChild: [authGuard],
        children:[
            { 
                path: 'home', 
                loadComponent: () => import('./pages/home/home').then(h => h.Home)
            },
            {
                path: "exercises",
                loadComponent: () => import('./pages/exercises/exercises').then(e => e.Exercises)
            }
        ]
    },
    { path: 'login', loadComponent: () => import('./pages/user/user-login-form/user-login-form').then(f=>f.UserLoginForm)},
    { path: '**', loadComponent: () => import('./errors/not-found/not-found').then(m=>m.NotFound)},
];
