import { Component, inject, OnInit } from '@angular/core';
import { ConfigHomeService } from './home-service';
import { AuthService } from '../core/login-service';

@Component({
  imports: [],
  selector: 'app-home',
  styleUrl: './home.scss',
  templateUrl: './home.html',
})
export class Home{
  private response = inject(ConfigHomeService)
  private log = inject(AuthService)
  mensagem = this.response.getDefaultMessage();
  // ngOnInit(): void {
  //   console.log("só testando")
  //   console.log(this.log.login());
  // }
}
