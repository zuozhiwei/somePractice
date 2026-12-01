package course;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.security.web.context.HttpSessionSecurityContextRepository;
import org.springframework.security.web.csrf.HttpSessionCsrfTokenRepository;
import org.springframework.stereotype.Component;
import java.util.List;

@Component
public class CourseSessions {
    private final HttpSessionSecurityContextRepository sessions;
    private final HttpSessionCsrfTokenRepository tokens;

    public record Identity(long id, String username) {}

    public CourseSessions(HttpSessionSecurityContextRepository sessions, HttpSessionCsrfTokenRepository tokens) {
        this.sessions = sessions;
        this.tokens = tokens;
    }

    // Call only after the user's password has been matched by the password encoder.
    public void signedIn(Identity identity, HttpServletRequest request, HttpServletResponse response) {
        if (request.getSession(false) != null) {
            request.changeSessionId();
        }
        var context = SecurityContextHolder.createEmptyContext();
        context.setAuthentication(UsernamePasswordAuthenticationToken.authenticated(identity, null, List.of()));
        SecurityContextHolder.setContext(context);
        sessions.saveContext(context, request, response);
        tokens.saveToken(null, request, response);
    }
}
