package course;

import java.util.Map;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.http.HttpStatus;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.crypto.bcrypt.BCryptPasswordEncoder;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.authentication.HttpStatusEntryPoint;
import org.springframework.security.web.context.HttpSessionSecurityContextRepository;
import org.springframework.security.web.csrf.CsrfToken;
import org.springframework.security.web.csrf.HttpSessionCsrfTokenRepository;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@Configuration
public class CourseSecurity {
    @Bean PasswordEncoder passwordEncoder() {
        return new BCryptPasswordEncoder();
    }

    @Bean HttpSessionSecurityContextRepository securityContextRepository() {
        return new HttpSessionSecurityContextRepository();
    }

    @Bean HttpSessionCsrfTokenRepository csrfTokens() {
        return new HttpSessionCsrfTokenRepository();
    }

    @Bean
    SecurityFilterChain filterChain(HttpSecurity http, HttpSessionSecurityContextRepository sessions, HttpSessionCsrfTokenRepository tokens,
        @Value("${course.accounts.enabled:false}") boolean accounts,
        @Value("${course.tasks.require-login:false}") boolean privateTasks) throws Exception {
        http.securityContext(context -> context.securityContextRepository(sessions))
            .exceptionHandling(errors -> errors.authenticationEntryPoint(new HttpStatusEntryPoint(HttpStatus.UNAUTHORIZED)))
            .csrf(csrf -> csrf.csrfTokenRepository(tokens).requireCsrfProtectionMatcher(request -> accounts
                && java.util.Set.of("POST", "PATCH", "DELETE", "PUT").contains(request.getMethod())
                && request.getServletPath().startsWith("/api/")))
            .authorizeHttpRequests(auth -> {
                auth.requestMatchers("/api/auth/me", "/api/auth/session-check").authenticated();
                if (privateTasks) auth.requestMatchers("/api/tasks", "/api/tasks/**").authenticated();
                auth.anyRequest().permitAll();
            })
            .logout(logout -> logout.logoutUrl("/api/auth/logout")
                .logoutSuccessHandler((request, response, authentication) -> response.setStatus(204)));
        return http.build();
    }
}

@RestController
class CourseCsrfEndpoint {
    @GetMapping("/api/auth/csrf")
    Map<String, String> csrf(CsrfToken token) {
        return Map.of("token", token.getToken(), "headerName", token.getHeaderName());
    }
}
